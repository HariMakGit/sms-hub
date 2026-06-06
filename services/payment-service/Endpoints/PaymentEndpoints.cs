using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Microsoft.EntityFrameworkCore;
using PaymentService.Data;
using PaymentService.Models;

namespace PaymentService.Endpoints;

public static class PaymentEndpoints
{
    private static readonly JsonSerializerOptions JsonOpts = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
    };

    public static void MapPaymentEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/payments");

        // POST /api/payments/topup — manual top-up
        g.MapPost("topup", async (TopUpRequest req, PaymentDbContext db, IHttpClientFactory httpClientFactory, ILoggerFactory loggerFactory) =>
        {
            var logger = loggerFactory.CreateLogger("PaymentEndpoints");
            if (string.IsNullOrWhiteSpace(req.TenantId))
                return Results.Problem("tenant_id is required", statusCode: 400);
            if (req.Amount <= 0)
                return Results.Problem("amount must be > 0", statusCode: 400);

            var tx = new PaymentTransaction
            {
                TenantId = req.TenantId,
                Amount = req.Amount,
                Currency = req.Currency ?? "USD",
                Provider = PaymentProvider.Manual,
                Status = PaymentStatus.Pending,
                Description = req.Description,
            };
            db.PaymentTransactions.Add(tx);
            await db.SaveChangesAsync();

            try
            {
                var client = httpClientFactory.CreateClient("billing");
                var payload = JsonSerializer.Serialize(
                    new { amount = tx.Amount, currency = tx.Currency }, JsonOpts);
                var response = await client.PostAsync(
                    $"/api/balances/{req.TenantId}/topup",
                    new StringContent(payload, Encoding.UTF8, "application/json"));

                if (response.IsSuccessStatusCode)
                {
                    tx.Status = PaymentStatus.Completed;
                }
                else
                {
                    logger.LogWarning("Billing topup failed for tenant {TenantId}: {Status}", req.TenantId, response.StatusCode);
                    tx.Status = PaymentStatus.Failed;
                }
            }
            catch (Exception ex)
            {
                logger.LogError(ex, "Billing API call failed for tenant {TenantId}", req.TenantId);
                tx.Status = PaymentStatus.Failed;
            }

            await db.SaveChangesAsync();
            return Results.Ok(tx);
        });

        // POST /api/payments/webhook/stripe
        g.MapPost("webhook/stripe", async (HttpContext ctx, PaymentDbContext db, IHttpClientFactory httpClientFactory, IConfiguration cfg, ILoggerFactory loggerFactory) =>
        {
            var logger = loggerFactory.CreateLogger("PaymentEndpoints");
            // Always return 200 to Stripe even on internal errors
            string body;
            using (var reader = new StreamReader(ctx.Request.Body))
                body = await reader.ReadToEndAsync();

            // Verify Stripe-Signature using HMAC-SHA256
            var webhookSecret = cfg["STRIPE_WEBHOOK_SECRET"];
            if (string.IsNullOrEmpty(webhookSecret))
            {
                logger.LogError("STRIPE_WEBHOOK_SECRET is not configured");
                return Results.BadRequest("Webhook secret not configured");
            }

            var sigHeader = ctx.Request.Headers["Stripe-Signature"].FirstOrDefault();
            if (!VerifyStripeSignature(body, sigHeader, webhookSecret))
            {
                logger.LogWarning("Stripe webhook signature verification failed");
                return Results.BadRequest("Invalid signature");
            }

            try
            {
                await ProcessStripeEventAsync(body, db, httpClientFactory, logger);
            }
            catch (Exception ex)
            {
                logger.LogError(ex, "Error processing Stripe webhook");
                // Return 200 to prevent Stripe retrying with a bad payload
            }

            return Results.Ok();
        });

        // GET /api/payments/transactions?tenant_id=&page=1&page_size=20
        g.MapGet("transactions", async (PaymentDbContext db, string? tenant_id, int page = 1, int page_size = 20) =>
        {
            page = Math.Max(1, page);
            page_size = Math.Clamp(page_size, 1, 200);

            var query = db.PaymentTransactions.AsQueryable();
            if (!string.IsNullOrEmpty(tenant_id))
                query = query.Where(t => t.TenantId == tenant_id);

            var total = await query.CountAsync();
            var transactions = await query
                .OrderByDescending(t => t.CreatedAt)
                .Skip((page - 1) * page_size)
                .Take(page_size)
                .ToListAsync();

            return Results.Ok(new { total, page, page_size, transactions });
        });

        // GET /api/payments/transactions/{id}
        g.MapGet("transactions/{id:guid}", async (Guid id, PaymentDbContext db) =>
        {
            var tx = await db.PaymentTransactions.FindAsync(id);
            return tx is null ? Results.NotFound() : Results.Ok(tx);
        });

        // GET /api/payments/auto-topup/{tenantId}
        g.MapGet("auto-topup/{tenantId}", async (string tenantId, PaymentDbContext db) =>
        {
            var rule = await db.AutoTopUpRules.FirstOrDefaultAsync(r => r.TenantId == tenantId);
            return rule is null ? Results.NotFound() : Results.Ok(rule);
        });

        // PUT /api/payments/auto-topup/{tenantId} — upsert
        g.MapPut("auto-topup/{tenantId}", async (string tenantId, UpsertAutoTopUpRequest req, PaymentDbContext db) =>
        {
            if (req.ThresholdAmount <= 0)
                return Results.Problem("threshold_amount must be > 0", statusCode: 400);
            if (req.TopUpAmount <= 0)
                return Results.Problem("topup_amount must be > 0", statusCode: 400);

            var rule = await db.AutoTopUpRules.FirstOrDefaultAsync(r => r.TenantId == tenantId);
            if (rule is null)
            {
                rule = new AutoTopUpRule { TenantId = tenantId };
                db.AutoTopUpRules.Add(rule);
            }

            rule.ThresholdAmount = req.ThresholdAmount;
            rule.TopUpAmount = req.TopUpAmount;
            rule.Currency = req.Currency ?? "USD";
            rule.Enabled = req.Enabled ?? true;
            await db.SaveChangesAsync();
            return Results.Ok(rule);
        });
    }

    private static bool VerifyStripeSignature(string payload, string? sigHeader, string secret)
    {
        if (string.IsNullOrEmpty(sigHeader)) return false;

        // Parse t= and v1= from the Stripe-Signature header
        // Format: t=<timestamp>,v1=<signature>[,v1=<signature>...]
        string? timestamp = null;
        var signatures = new List<string>();

        foreach (var part in sigHeader.Split(','))
        {
            var kv = part.Trim().Split('=', 2);
            if (kv.Length != 2) continue;
            if (kv[0] == "t") timestamp = kv[1];
            else if (kv[0] == "v1") signatures.Add(kv[1]);
        }

        if (timestamp is null || signatures.Count == 0) return false;

        var signedPayload = $"{timestamp}.{payload}";
        var keyBytes = Encoding.UTF8.GetBytes(secret);
        var payloadBytes = Encoding.UTF8.GetBytes(signedPayload);

        using var hmac = new HMACSHA256(keyBytes);
        var expected = Convert.ToHexString(hmac.ComputeHash(payloadBytes)).ToLower();

        return signatures.Any(s => s == expected);
    }

    private static async Task ProcessStripeEventAsync(
        string body,
        PaymentDbContext db,
        IHttpClientFactory httpClientFactory,
        ILogger logger)
    {
        using var doc = JsonDocument.Parse(body);
        var root = doc.RootElement;

        if (!root.TryGetProperty("type", out var typeEl)) return;
        var eventType = typeEl.GetString();

        if (eventType != "checkout.session.completed") return;

        if (!root.TryGetProperty("data", out var dataEl)) return;
        if (!dataEl.TryGetProperty("object", out var sessionEl)) return;

        // Extract session id for idempotency
        var sessionId = sessionEl.TryGetProperty("id", out var idEl) ? idEl.GetString() : null;
        if (string.IsNullOrEmpty(sessionId)) return;

        // Idempotency check
        if (await db.PaymentTransactions.AnyAsync(t => t.ProviderTxId == sessionId)) return;

        // Extract metadata.tenant_id
        if (!sessionEl.TryGetProperty("metadata", out var metaEl)) return;
        var tenantId = metaEl.TryGetProperty("tenant_id", out var tidEl) ? tidEl.GetString() : null;
        if (string.IsNullOrEmpty(tenantId)) return;

        // Extract amount_total (cents) and currency
        var amountCents = sessionEl.TryGetProperty("amount_total", out var amtEl) ? amtEl.GetInt64() : 0L;
        var currency = sessionEl.TryGetProperty("currency", out var curEl) ? curEl.GetString() ?? "USD" : "USD";
        var amount = amountCents / 100m;

        var tx = new PaymentTransaction
        {
            TenantId = tenantId,
            Amount = amount,
            Currency = currency.ToUpperInvariant(),
            Status = PaymentStatus.Completed,
            Provider = PaymentProvider.Stripe,
            ProviderTxId = sessionId,
            Description = $"Stripe checkout.session.completed {sessionId}",
        };
        db.PaymentTransactions.Add(tx);
        await db.SaveChangesAsync();

        // Call billing-api topup
        var client = httpClientFactory.CreateClient("billing");
        var payload = JsonSerializer.Serialize(
            new { amount = tx.Amount, currency = tx.Currency }, JsonOpts);
        var response = await client.PostAsync(
            $"/api/balances/{tenantId}/topup",
            new StringContent(payload, Encoding.UTF8, "application/json"));

        if (!response.IsSuccessStatusCode)
        {
            logger.LogWarning("Billing topup failed for Stripe webhook tenant {TenantId}: {Status}", tenantId, response.StatusCode);
        }
    }
}

public record TopUpRequest(string TenantId, decimal Amount, string? Currency, string? Description);
public record UpsertAutoTopUpRequest(decimal ThresholdAmount, decimal TopUpAmount, string? Currency, bool? Enabled);
