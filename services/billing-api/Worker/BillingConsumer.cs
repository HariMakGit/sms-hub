using System.Buffers;
using System.Text.Json;
using BillingApi.Data;
using BillingApi.Models;
using DotPulsar;
using DotPulsar.Extensions;
using Microsoft.EntityFrameworkCore;

namespace BillingApi.Worker;

public class BillingConsumer(
    IConfiguration cfg,
    IServiceProvider services,
    ILogger<BillingConsumer> logger
) : BackgroundService
{
    private static readonly JsonSerializerOptions JsonOpts = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
    };

    private readonly string _pulsarUrl = cfg["PULSAR_URL"] ?? "pulsar://localhost:6650";
    private readonly string _dlrTopic = cfg["DLR_TOPIC"] ?? "persistent://public/default/delivery.dlr";
    private readonly string _subscription = cfg["DLR_SUBSCRIPTION"] ?? "billing-api";

    protected override async Task ExecuteAsync(CancellationToken stoppingToken)
    {
        while (!stoppingToken.IsCancellationRequested)
        {
            try
            {
                await ConsumeAsync(stoppingToken);
            }
            catch (OperationCanceledException) { break; }
            catch (Exception ex)
            {
                logger.LogError(ex, "Billing consumer crashed, restarting in 5s");
                await Task.Delay(TimeSpan.FromSeconds(5), stoppingToken);
            }
        }
    }

    private async Task ConsumeAsync(CancellationToken ct)
    {
        await using var client = PulsarClient.Builder()
            .ServiceUrl(new Uri(_pulsarUrl))
            .Build();

        await using var consumer = client.NewConsumer(Schema.ByteArray)
            .Topic(_dlrTopic)
            .SubscriptionName(_subscription)
            .SubscriptionType(SubscriptionType.Shared)
            .InitialPosition(SubscriptionInitialPosition.Earliest)
            .Create();

        logger.LogInformation("Billing consumer ready on {Topic}", _dlrTopic);

        await foreach (var message in consumer.Messages(ct))
        {
            try
            {
                var bytes = message.Data.ToArray();
                await ProcessAsync(bytes, ct);
                await consumer.Acknowledge(message, ct);
            }
            catch (Exception ex) when (ex is not OperationCanceledException)
            {
                logger.LogWarning(ex, "Billing message processing failed — will be redelivered");
            }
        }
    }

    private async Task ProcessAsync(byte[] payload, CancellationToken ct)
    {
        var dlr = JsonSerializer.Deserialize<DlrEvent>(payload, JsonOpts);
        if (dlr is null || string.IsNullOrEmpty(dlr.MessageUuid)) return;

        using var scope = services.CreateScope();
        var db = scope.ServiceProvider.GetRequiredService<BillingDbContext>();

        // Idempotency check — safe against Pulsar re-delivery.
        if (await db.BillingRecords.AnyAsync(r => r.MessageUuid == dlr.MessageUuid, ct))
        {
            logger.LogDebug("Skipping duplicate billing for {Uuid}", dlr.MessageUuid);
            return;
        }

        var rateCard = await FindRateCardAsync(db, dlr.TenantId, dlr.DestinationAddr, ct);
        if (rateCard is null)
            logger.LogWarning("No rate card for tenant={Tenant} dest={Dest} — billing at zero",
                dlr.TenantId, dlr.DestinationAddr);

        var rate = rateCard?.RatePerMessage ?? 0m;
        var currency = rateCard?.Currency ?? "USD";
        var dest = dlr.DestinationAddr.TrimStart('+');

        await using var tx = await db.Database.BeginTransactionAsync(ct);
        try
        {
            // Ensure a balance row exists (upsert with zero initial balance).
            await db.Database.ExecuteSqlAsync(
                $"""
                INSERT INTO billing_tenant_balances (tenant_id, balance, currency, credit_limit, updated_at)
                VALUES ({dlr.TenantId}, 0, {currency}, 0, NOW())
                ON CONFLICT (tenant_id) DO NOTHING
                """, ct);

            if (rate > 0)
            {
                await db.Database.ExecuteSqlAsync(
                    $"UPDATE billing_tenant_balances SET balance = balance - {rate}, updated_at = NOW() WHERE tenant_id = {dlr.TenantId}",
                    ct);
            }

            db.BillingRecords.Add(new BillingRecord
            {
                MessageUuid = dlr.MessageUuid,
                TenantId = dlr.TenantId,
                CarrierId = dlr.CarrierId,
                DestinationAddr = dest,
                Status = dlr.Status,
                RatePerMessage = rate,
                Currency = currency,
                DoneAtMs = dlr.DoneAtMs,
            });
            await db.SaveChangesAsync(ct);
            await tx.CommitAsync(ct);

            logger.LogInformation(
                "Billed {Uuid} tenant={Tenant} rate={Rate}{Currency} status={Status}",
                dlr.MessageUuid, dlr.TenantId, rate, currency, dlr.Status);
        }
        catch (DbUpdateException ex) when (IsDuplicateKey(ex))
        {
            // Another consumer instance billed this message concurrently — safe to ignore.
            await tx.RollbackAsync(ct);
            logger.LogDebug("Concurrent duplicate billing for {Uuid}, skipping", dlr.MessageUuid);
        }
        catch
        {
            await tx.RollbackAsync(ct);
            throw;
        }
    }

    private async Task<RateCard?> FindRateCardAsync(
        BillingDbContext db, string tenantId, string dest, CancellationToken ct)
    {
        var normalized = dest.TrimStart('+');
        var cards = await db.RateCards
            .Where(r => r.Active && (r.TenantId == tenantId || r.TenantId == ""))
            .ToListAsync(ct);

        return cards
            .Where(r => r.DestinationPrefix == "" || normalized.StartsWith(r.DestinationPrefix))
            .OrderByDescending(r => r.DestinationPrefix.Length)
            .ThenBy(r => r.TenantId == tenantId ? 0 : 1)  // prefer tenant-specific over default
            .FirstOrDefault();
    }

    private static bool IsDuplicateKey(DbUpdateException ex) =>
        ex.InnerException?.Message.Contains("23505") == true ||
        ex.InnerException?.Message.Contains("duplicate key") == true;
}

// Mirrors delivery-manager's DLREvent JSON field names.
file record DlrEvent(
    string MessageUuid,
    string TenantId,
    string CarrierId,
    string CarrierMsgId,
    string SourceAddr,
    string DestinationAddr,
    string Status,
    string ErrorCode,
    long DoneAtMs
);
