using CampaignService.Data;
using CampaignService.Models;
using Microsoft.EntityFrameworkCore;

namespace CampaignService.Endpoints;

public static class CampaignEndpoints
{
    public static void MapCampaignEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/campaigns");

        // GET /api/campaigns?tenant_id=
        g.MapGet("", async (CampaignDbContext db, string? tenant_id) =>
        {
            var query = db.Campaigns.AsQueryable();
            if (!string.IsNullOrEmpty(tenant_id))
                query = query.Where(c => c.TenantId == tenant_id);
            var campaigns = await query.OrderByDescending(c => c.CreatedAt).ToListAsync();
            return Results.Ok(campaigns);
        });

        // POST /api/campaigns
        g.MapPost("", async (CreateCampaignRequest req, CampaignDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(req.TenantId))
                return Results.Problem("tenant_id is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.Name))
                return Results.Problem("name is required", statusCode: 400);
            if (!await db.ContactLists.AnyAsync(l => l.Id == req.ListId))
                return Results.Problem($"ContactList {req.ListId} not found", statusCode: 400);
            if (!await db.MessageTemplates.AnyAsync(t => t.Id == req.TemplateId))
                return Results.Problem($"Template {req.TemplateId} not found", statusCode: 400);

            var campaign = new Campaign
            {
                TenantId = req.TenantId,
                Name = req.Name,
                ListId = req.ListId,
                TemplateId = req.TemplateId,
                SenderID = req.SenderId ?? "",
                Status = req.ScheduledAt.HasValue ? CampaignStatus.Scheduled : CampaignStatus.Draft,
                ScheduledAt = req.ScheduledAt,
            };
            db.Campaigns.Add(campaign);
            await db.SaveChangesAsync();
            return Results.Created($"/api/campaigns/{campaign.Id}", campaign);
        });

        // GET /api/campaigns/{id}
        g.MapGet("{id:guid}", async (Guid id, CampaignDbContext db) =>
        {
            var campaign = await db.Campaigns.FindAsync(id);
            return campaign is null ? Results.NotFound() : Results.Ok(campaign);
        });

        // GET /api/campaigns/{id}/stats
        g.MapGet("{id:guid}/stats", async (Guid id, CampaignDbContext db) =>
        {
            var campaign = await db.Campaigns.FindAsync(id);
            if (campaign is null) return Results.NotFound();

            var totalContacts = await db.Contacts.CountAsync(c => c.ListId == campaign.ListId);
            return Results.Ok(new
            {
                status = campaign.Status,
                sent_count = campaign.SentCount,
                failed_count = campaign.FailedCount,
                total_contacts = totalContacts
            });
        });

        // POST /api/campaigns/{id}/start — Draft/Scheduled → Running
        g.MapPost("{id:guid}/start", async (Guid id, CampaignDbContext db) =>
        {
            var campaign = await db.Campaigns.FindAsync(id);
            if (campaign is null) return Results.NotFound();
            if (campaign.Status != CampaignStatus.Draft && campaign.Status != CampaignStatus.Scheduled)
                return Results.Problem($"Cannot start a campaign in status {campaign.Status}", statusCode: 400);

            campaign.Status = CampaignStatus.Running;
            campaign.StartedAt = DateTime.UtcNow;
            await db.SaveChangesAsync();
            return Results.Ok(campaign);
        });

        // POST /api/campaigns/{id}/pause — Running → Paused
        g.MapPost("{id:guid}/pause", async (Guid id, CampaignDbContext db) =>
        {
            var campaign = await db.Campaigns.FindAsync(id);
            if (campaign is null) return Results.NotFound();
            if (campaign.Status != CampaignStatus.Running)
                return Results.Problem($"Cannot pause a campaign in status {campaign.Status}", statusCode: 400);

            campaign.Status = CampaignStatus.Paused;
            await db.SaveChangesAsync();
            return Results.Ok(campaign);
        });

        // POST /api/campaigns/{id}/resume — Paused → Running
        g.MapPost("{id:guid}/resume", async (Guid id, CampaignDbContext db) =>
        {
            var campaign = await db.Campaigns.FindAsync(id);
            if (campaign is null) return Results.NotFound();
            if (campaign.Status != CampaignStatus.Paused)
                return Results.Problem($"Cannot resume a campaign in status {campaign.Status}", statusCode: 400);

            campaign.Status = CampaignStatus.Running;
            await db.SaveChangesAsync();
            return Results.Ok(campaign);
        });
    }
}

public record CreateCampaignRequest(
    string TenantId,
    string Name,
    Guid ListId,
    Guid TemplateId,
    string? SenderId,
    DateTime? ScheduledAt);
