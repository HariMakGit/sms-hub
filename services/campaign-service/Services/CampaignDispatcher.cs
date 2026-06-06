using System.Text.Json;
using CampaignService.Data;
using CampaignService.Models;
using DotPulsar;
using DotPulsar.Extensions;
using Microsoft.EntityFrameworkCore;

namespace CampaignService.Services;

public class CampaignDispatcher(
    IConfiguration cfg,
    IServiceProvider services,
    ILogger<CampaignDispatcher> logger
) : BackgroundService
{
    private static readonly JsonSerializerOptions JsonOpts = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
    };

    private readonly string _pulsarUrl = cfg["PULSAR_URL"] ?? "pulsar://localhost:6650";
    private const string IngestTopic = "persistent://public/default/ingest.smpp.raw";
    private const int PageSize = 100;
    private const int PollIntervalMs = 5000;

    protected override async Task ExecuteAsync(CancellationToken stoppingToken)
    {
        while (!stoppingToken.IsCancellationRequested)
        {
            try
            {
                await DispatchAllRunningAsync(stoppingToken);
            }
            catch (OperationCanceledException) { break; }
            catch (Exception ex)
            {
                logger.LogError(ex, "CampaignDispatcher error, retrying in 5s");
            }

            await Task.Delay(PollIntervalMs, stoppingToken);
        }
    }

    private async Task DispatchAllRunningAsync(CancellationToken ct)
    {
        using var scope = services.CreateScope();
        var db = scope.ServiceProvider.GetRequiredService<CampaignDbContext>();

        var runningCampaigns = await db.Campaigns
            .Where(c => c.Status == CampaignStatus.Running)
            .ToListAsync(ct);

        if (runningCampaigns.Count == 0) return;

        await using var client = PulsarClient.Builder()
            .ServiceUrl(new Uri(_pulsarUrl))
            .Build();

        await using var producer = client.NewProducer(Schema.ByteArray)
            .Topic(IngestTopic)
            .Create();

        foreach (var campaign in runningCampaigns)
        {
            // Re-load campaign inside this scope to get fresh status
            var freshCampaign = await db.Campaigns.FindAsync([campaign.Id], ct);
            if (freshCampaign is null || freshCampaign.Status != CampaignStatus.Running)
                continue;

            await DispatchCampaignAsync(db, producer, freshCampaign, ct);
        }
    }

    private async Task DispatchCampaignAsync(
        CampaignDbContext db,
        DotPulsar.Abstractions.IProducer<ReadOnlyMemory<byte>> producer,
        Campaign campaign,
        CancellationToken ct)
    {
        var template = await db.MessageTemplates.FindAsync([campaign.TemplateId], ct);
        if (template is null)
        {
            logger.LogWarning("Template {TemplateId} not found for campaign {CampaignId}", campaign.TemplateId, campaign.Id);
            campaign.Status = CampaignStatus.Failed;
            await db.SaveChangesAsync(ct);
            return;
        }

        var totalContacts = await db.Contacts.CountAsync(c => c.ListId == campaign.ListId, ct);
        int page = 0;
        int sentCount = 0;

        while (true)
        {
            // Check if campaign was paused/stopped externally
            var currentStatus = await db.Campaigns
                .Where(c => c.Id == campaign.Id)
                .Select(c => c.Status)
                .FirstOrDefaultAsync(ct);

            if (currentStatus != CampaignStatus.Running)
            {
                logger.LogInformation("Campaign {Id} status changed to {Status}, stopping dispatch", campaign.Id, currentStatus);
                return;
            }

            var contacts = await db.Contacts
                .Where(c => c.ListId == campaign.ListId)
                .OrderBy(c => c.CreatedAt)
                .Skip(page * PageSize)
                .Take(PageSize)
                .ToListAsync(ct);

            if (contacts.Count == 0) break;

            foreach (var contact in contacts)
            {
                var rendered = TemplateRenderer.Render(template.Body, contact);
                var envelope = new MessageEnvelope
                {
                    MessageUuid = Guid.NewGuid().ToString(),
                    TenantId = campaign.TenantId,
                    SourceAddr = campaign.SenderID,
                    DestinationAddr = contact.Msisdn,
                    ShortMessage = rendered,
                    Encoding = "GSM7",
                    Protocol = "HTTP",
                    ReceivedAtMs = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds(),
                    CarrierSessionId = "",
                    Metadata = new Dictionary<string, string>
                    {
                        ["campaign_id"] = campaign.Id.ToString()
                    }
                };

                var json = JsonSerializer.SerializeToUtf8Bytes(envelope, JsonOpts);
                await producer.Send(new ReadOnlyMemory<byte>(json), ct);

                sentCount++;
            }

            // Update sent count after each page
            await db.Database.ExecuteSqlAsync(
                $"UPDATE campaigns SET sent_count = {sentCount}, updated_at = NOW() WHERE id = {campaign.Id}",
                ct);

            if (contacts.Count < PageSize) break;
            page++;
        }

        // Mark campaign completed
        campaign.Status = CampaignStatus.Completed;
        campaign.CompletedAt = DateTime.UtcNow;
        campaign.SentCount = sentCount;
        await db.SaveChangesAsync(ct);

        logger.LogInformation("Campaign {Id} completed — {Sent}/{Total} messages dispatched",
            campaign.Id, sentCount, totalContacts);
    }
}

file record MessageEnvelope
{
    public string MessageUuid { get; init; } = "";
    public string TenantId { get; init; } = "";
    public string SourceAddr { get; init; } = "";
    public string DestinationAddr { get; init; } = "";
    public string ShortMessage { get; init; } = "";
    public string Encoding { get; init; } = "GSM7";
    public string Protocol { get; init; } = "HTTP";
    public long ReceivedAtMs { get; init; }
    public string CarrierSessionId { get; init; } = "";
    public Dictionary<string, string> Metadata { get; init; } = new();
}
