using ConfigService.Data;
using ConfigService.Models;
using Microsoft.EntityFrameworkCore;
using Route = ConfigService.Models.Route;

namespace ConfigService.Endpoints;

public static class RouteEndpoints
{
    public static void MapRouteEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/routes");

        g.MapGet("", async (ConfigDbContext db, Guid? carrierId, string? tenantId) =>
        {
            var q = db.Routes.AsQueryable();
            if (carrierId.HasValue) q = q.Where(r => r.CarrierId == carrierId.Value);
            if (tenantId is not null) q = q.Where(r => r.TenantId == tenantId);
            return await q.OrderBy(r => r.DestinationPrefix).ThenBy(r => r.Priority).ToListAsync();
        });

        // Export in routing-engine JSON format — register before {id:guid} to be explicit.
        g.MapGet("export", async (ConfigDbContext db) =>
        {
            var rows = await db.Routes
                .Where(r => r.Active)
                .Include(r => r.Carrier)
                .OrderBy(r => r.DestinationPrefix)
                .ThenBy(r => r.Priority)
                .ToListAsync();

            var export = rows.Select(r => new RouteExport(
                id: r.Id.ToString(),
                carrier_id: r.CarrierId.ToString(),
                carrier_smpp_host: r.Carrier!.SmppHost,
                carrier_smpp_port: r.Carrier.SmppPort,
                destination_prefix: r.DestinationPrefix,
                tenant_id: r.TenantId,
                cost_per_message: (double)r.CostPerMessage,
                currency: r.Currency,
                priority: r.Priority,
                tps_limit: r.TpsLimit,
                daily_limit: r.DailyLimit,
                active: r.Active
            ));
            return Results.Ok(export);
        });

        g.MapGet("{id:guid}", async (Guid id, ConfigDbContext db) =>
            await db.Routes.Include(r => r.Carrier).FirstOrDefaultAsync(r => r.Id == id) is Route r
                ? Results.Ok(r)
                : Results.NotFound());

        g.MapPost("", async (RouteRequest req, ConfigDbContext db) =>
        {
            if (req.CarrierId == Guid.Empty)
                return Results.Problem("carrier_id is required", statusCode: 400);
            if (!await db.Carriers.AnyAsync(c => c.Id == req.CarrierId))
                return Results.Problem("carrier not found", statusCode: 400);

            var route = new Route
            {
                CarrierId = req.CarrierId,
                DestinationPrefix = req.DestinationPrefix ?? "",
                TenantId = req.TenantId ?? "",
                Strategy = req.Strategy ?? "LCR",
                CostPerMessage = req.CostPerMessage ?? 0,
                Currency = req.Currency ?? "USD",
                Priority = req.Priority ?? 100,
                TpsLimit = req.TpsLimit ?? 0,
                DailyLimit = req.DailyLimit ?? 0,
                Active = req.Active ?? true,
            };
            db.Routes.Add(route);
            await db.SaveChangesAsync();
            return Results.Created($"/api/routes/{route.Id}", route);
        });

        g.MapPut("{id:guid}", async (Guid id, RouteRequest req, ConfigDbContext db) =>
        {
            var route = await db.Routes.FindAsync(id);
            if (route is null) return Results.NotFound();

            if (req.CarrierId != Guid.Empty) route.CarrierId = req.CarrierId;
            if (req.DestinationPrefix is not null) route.DestinationPrefix = req.DestinationPrefix;
            if (req.TenantId is not null) route.TenantId = req.TenantId;
            if (req.Strategy is not null) route.Strategy = req.Strategy;
            if (req.CostPerMessage.HasValue) route.CostPerMessage = req.CostPerMessage.Value;
            if (req.Currency is not null) route.Currency = req.Currency;
            if (req.Priority.HasValue) route.Priority = req.Priority.Value;
            if (req.TpsLimit.HasValue) route.TpsLimit = req.TpsLimit.Value;
            if (req.DailyLimit.HasValue) route.DailyLimit = req.DailyLimit.Value;
            if (req.Active.HasValue) route.Active = req.Active.Value;

            await db.SaveChangesAsync();
            return Results.Ok(route);
        });

        g.MapDelete("{id:guid}", async (Guid id, ConfigDbContext db) =>
        {
            var route = await db.Routes.FindAsync(id);
            if (route is null) return Results.NotFound();
            db.Routes.Remove(route);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });
    }
}

public record RouteRequest(
    Guid CarrierId,
    string? DestinationPrefix,
    string? TenantId,
    string? Strategy,
    decimal? CostPerMessage,
    string? Currency,
    int? Priority,
    int? TpsLimit,
    long? DailyLimit,
    bool? Active
);

// Matches the routing-engine's model.Route JSON field names exactly.
public record RouteExport(
    string id,
    string carrier_id,
    string carrier_smpp_host,
    int carrier_smpp_port,
    string destination_prefix,
    string tenant_id,
    double cost_per_message,
    string currency,
    int priority,
    int tps_limit,
    long daily_limit,
    bool active
);
