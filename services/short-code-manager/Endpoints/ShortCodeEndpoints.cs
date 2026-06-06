using Microsoft.EntityFrameworkCore;
using ShortCodeManager.Data;
using ShortCodeManager.Models;

namespace ShortCodeManager.Endpoints;

public static class ShortCodeEndpoints
{
    private static readonly HashSet<string> ValidTypes = ["Shared", "Dedicated"];
    private static readonly HashSet<string> ValidStatuses = ["Active", "Inactive", "Pending"];
    private static readonly HashSet<string> ValidActions = ["Unsubscribe", "SendResponse", "ForwardWebhook"];

    public static void MapShortCodeEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/short-codes");

        // GET /api/short-codes?tenant_id=
        g.MapGet("", async (string? tenant_id, ShortCodeDbContext db) =>
        {
            var query = db.ShortCodes.AsQueryable();
            if (!string.IsNullOrWhiteSpace(tenant_id))
                query = query.Where(s => s.TenantId == tenant_id);
            return await query.OrderBy(s => s.CreatedAt).ToListAsync();
        });

        // POST /api/short-codes
        g.MapPost("", async (CreateShortCodeRequest req, ShortCodeDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(req.TenantId))
                return Results.Problem("tenant_id is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.ShortCode))
                return Results.Problem("short_code is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.CountryCode) || req.CountryCode.Length != 2)
                return Results.Problem("country_code must be a 2-character ISO code", statusCode: 400);
            if (!string.IsNullOrWhiteSpace(req.Type) && !ValidTypes.Contains(req.Type))
                return Results.Problem($"type must be one of: {string.Join(", ", ValidTypes)}", statusCode: 400);

            var sc = new ShortCode
            {
                TenantId = req.TenantId,
                Code = req.ShortCode,
                CountryCode = req.CountryCode.ToUpperInvariant(),
                Type = req.Type ?? "Shared",
                Description = req.Description,
            };
            db.ShortCodes.Add(sc);
            await db.SaveChangesAsync();
            return Results.Created($"/api/short-codes/{sc.Id}", sc);
        });

        // GET /api/short-codes/{id}
        g.MapGet("{id:guid}", async (Guid id, ShortCodeDbContext db) =>
            await db.ShortCodes.FindAsync(id) is ShortCode sc
                ? Results.Ok(sc)
                : Results.NotFound());

        // PUT /api/short-codes/{id}/status
        g.MapPut("{id:guid}/status", async (Guid id, UpdateStatusRequest req, ShortCodeDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(req.Status) || !ValidStatuses.Contains(req.Status))
                return Results.Problem($"status must be one of: {string.Join(", ", ValidStatuses)}", statusCode: 400);

            var sc = await db.ShortCodes.FindAsync(id);
            if (sc is null) return Results.NotFound();

            sc.Status = req.Status;
            await db.SaveChangesAsync();
            return Results.Ok(sc);
        });

        // GET /api/short-codes/{id}/keywords
        g.MapGet("{id:guid}/keywords", async (Guid id, ShortCodeDbContext db) =>
        {
            if (!await db.ShortCodes.AnyAsync(s => s.Id == id))
                return Results.NotFound();
            var keywords = await db.Keywords
                .Where(k => k.ShortCodeId == id)
                .OrderBy(k => k.CreatedAt)
                .ToListAsync();
            return Results.Ok(keywords);
        });

        // POST /api/short-codes/{id}/keywords
        g.MapPost("{id:guid}/keywords", async (Guid id, CreateKeywordRequest req, ShortCodeDbContext db) =>
        {
            if (!await db.ShortCodes.AnyAsync(s => s.Id == id))
                return Results.NotFound();
            if (string.IsNullOrWhiteSpace(req.Keyword))
                return Results.Problem("keyword is required", statusCode: 400);
            if (!string.IsNullOrWhiteSpace(req.Action) && !ValidActions.Contains(req.Action))
                return Results.Problem($"action must be one of: {string.Join(", ", ValidActions)}", statusCode: 400);
            if (req.Action == "ForwardWebhook" && string.IsNullOrWhiteSpace(req.WebhookUrl))
                return Results.Problem("webhook_url is required when action is ForwardWebhook", statusCode: 400);

            var keyword = new Keyword
            {
                ShortCodeId = id,
                Word = req.Keyword,
                Action = req.Action ?? "SendResponse",
                ResponseText = req.ResponseText,
                WebhookUrl = req.WebhookUrl,
                CaseSensitive = req.CaseSensitive ?? false,
            };
            db.Keywords.Add(keyword);
            await db.SaveChangesAsync();
            return Results.Created($"/api/short-codes/{id}/keywords/{keyword.Id}", keyword);
        });

        // DELETE /api/short-codes/{id}/keywords/{keywordId}
        g.MapDelete("{id:guid}/keywords/{keywordId:guid}", async (Guid id, Guid keywordId, ShortCodeDbContext db) =>
        {
            var keyword = await db.Keywords.FirstOrDefaultAsync(k => k.Id == keywordId && k.ShortCodeId == id);
            if (keyword is null) return Results.NotFound();
            db.Keywords.Remove(keyword);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });

        // POST /api/short-codes/{id}/keywords/match
        g.MapPost("{id:guid}/keywords/match", async (Guid id, MatchRequest req, ShortCodeDbContext db) =>
        {
            if (!await db.ShortCodes.AnyAsync(s => s.Id == id))
                return Results.NotFound();
            if (string.IsNullOrWhiteSpace(req.Text))
                return Results.Problem("text is required", statusCode: 400);

            var keywords = await db.Keywords
                .Where(k => k.ShortCodeId == id)
                .OrderBy(k => k.CreatedAt)
                .ToListAsync();

            foreach (var kw in keywords)
            {
                var comparison = kw.CaseSensitive
                    ? StringComparison.Ordinal
                    : StringComparison.OrdinalIgnoreCase;
                if (req.Text.StartsWith(kw.Word, comparison))
                    return Results.Ok(kw);
            }
            return Results.NotFound();
        });

        // GET /api/short-codes/{id}/mo-routes
        g.MapGet("{id:guid}/mo-routes", async (Guid id, ShortCodeDbContext db) =>
        {
            if (!await db.ShortCodes.AnyAsync(s => s.Id == id))
                return Results.NotFound();
            var routes = await db.MoRoutes
                .Where(r => r.ShortCodeId == id)
                .OrderBy(r => r.CreatedAt)
                .ToListAsync();
            return Results.Ok(routes);
        });

        // POST /api/short-codes/{id}/mo-routes
        g.MapPost("{id:guid}/mo-routes", async (Guid id, CreateMoRouteRequest req, ShortCodeDbContext db) =>
        {
            if (!await db.ShortCodes.AnyAsync(s => s.Id == id))
                return Results.NotFound();
            if (string.IsNullOrWhiteSpace(req.TenantId))
                return Results.Problem("tenant_id is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.WebhookUrl))
                return Results.Problem("webhook_url is required", statusCode: 400);

            var route = new MoRoute
            {
                ShortCodeId = id,
                TenantId = req.TenantId,
                WebhookUrl = req.WebhookUrl,
                Active = true,
            };
            db.MoRoutes.Add(route);
            await db.SaveChangesAsync();
            return Results.Created($"/api/short-codes/{id}/mo-routes/{route.Id}", route);
        });
    }
}

public record CreateShortCodeRequest(
    string? TenantId,
    string? ShortCode,
    string? CountryCode,
    string? Type,
    string? Description
);

public record UpdateStatusRequest(string? Status);

public record CreateKeywordRequest(
    string? Keyword,
    string? Action,
    string? ResponseText,
    string? WebhookUrl,
    bool? CaseSensitive
);

public record MatchRequest(string? Text);

public record CreateMoRouteRequest(
    string? TenantId,
    string? WebhookUrl
);
