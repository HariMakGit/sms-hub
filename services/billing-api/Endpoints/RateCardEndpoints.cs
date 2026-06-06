using BillingApi.Data;
using BillingApi.Models;
using Microsoft.EntityFrameworkCore;

namespace BillingApi.Endpoints;

public static class RateCardEndpoints
{
    public static void MapRateCardEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/rate-cards");

        g.MapGet("", async (BillingDbContext db, string? tenantId) =>
        {
            var q = db.RateCards.AsQueryable();
            if (tenantId is not null) q = q.Where(r => r.TenantId == tenantId);
            return await q.OrderBy(r => r.TenantId).ThenByDescending(r => r.DestinationPrefix.Length).ToListAsync();
        });

        g.MapGet("{id:guid}", async (Guid id, BillingDbContext db) =>
            await db.RateCards.FindAsync(id) is RateCard r ? Results.Ok(r) : Results.NotFound());

        g.MapPost("", async (RateCardRequest req, BillingDbContext db) =>
        {
            if (req.RatePerMessage is null || req.RatePerMessage < 0)
                return Results.Problem("rate_per_message must be >= 0", statusCode: 400);

            var card = new RateCard
            {
                TenantId = req.TenantId ?? "",
                DestinationPrefix = req.DestinationPrefix ?? "",
                RatePerMessage = req.RatePerMessage.Value,
                Currency = req.Currency ?? "USD",
                Active = req.Active ?? true,
            };
            db.RateCards.Add(card);
            await db.SaveChangesAsync();
            return Results.Created($"/api/rate-cards/{card.Id}", card);
        });

        g.MapPut("{id:guid}", async (Guid id, RateCardRequest req, BillingDbContext db) =>
        {
            var card = await db.RateCards.FindAsync(id);
            if (card is null) return Results.NotFound();

            if (req.TenantId is not null) card.TenantId = req.TenantId;
            if (req.DestinationPrefix is not null) card.DestinationPrefix = req.DestinationPrefix;
            if (req.RatePerMessage.HasValue) card.RatePerMessage = req.RatePerMessage.Value;
            if (req.Currency is not null) card.Currency = req.Currency;
            if (req.Active.HasValue) card.Active = req.Active.Value;

            await db.SaveChangesAsync();
            return Results.Ok(card);
        });

        g.MapDelete("{id:guid}", async (Guid id, BillingDbContext db) =>
        {
            var card = await db.RateCards.FindAsync(id);
            if (card is null) return Results.NotFound();
            db.RateCards.Remove(card);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });
    }
}

public record RateCardRequest(
    string? TenantId,
    string? DestinationPrefix,
    decimal? RatePerMessage,
    string? Currency,
    bool? Active
);
