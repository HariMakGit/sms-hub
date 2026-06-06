using ConfigService.Data;
using ConfigService.Models;
using Microsoft.EntityFrameworkCore;

namespace ConfigService.Endpoints;

public static class TenantEndpoints
{
    public static void MapTenantEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/tenants");

        g.MapGet("", async (ConfigDbContext db) =>
            await db.Tenants.OrderBy(t => t.Name).ToListAsync());

        g.MapGet("{id:guid}", async (Guid id, ConfigDbContext db) =>
            await db.Tenants.FindAsync(id) is Tenant t
                ? Results.Ok(t)
                : Results.NotFound());

        g.MapPost("", async (TenantRequest req, ConfigDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(req.Name))
                return Results.Problem("name is required", statusCode: 400);

            var tenant = new Tenant
            {
                Name = req.Name,
                Status = req.Status ?? "ACTIVE",
                MaxTps = req.MaxTps ?? 100,
                DailyQuota = req.DailyQuota ?? 0,
            };
            db.Tenants.Add(tenant);
            await db.SaveChangesAsync();
            return Results.Created($"/api/tenants/{tenant.Id}", tenant);
        });

        g.MapPut("{id:guid}", async (Guid id, TenantRequest req, ConfigDbContext db) =>
        {
            var tenant = await db.Tenants.FindAsync(id);
            if (tenant is null) return Results.NotFound();

            if (!string.IsNullOrWhiteSpace(req.Name)) tenant.Name = req.Name;
            if (req.Status is not null) tenant.Status = req.Status;
            if (req.MaxTps.HasValue) tenant.MaxTps = req.MaxTps.Value;
            if (req.DailyQuota.HasValue) tenant.DailyQuota = req.DailyQuota.Value;

            await db.SaveChangesAsync();
            return Results.Ok(tenant);
        });

        g.MapDelete("{id:guid}", async (Guid id, ConfigDbContext db) =>
        {
            var tenant = await db.Tenants.FindAsync(id);
            if (tenant is null) return Results.NotFound();
            db.Tenants.Remove(tenant);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });
    }
}

public record TenantRequest(
    string? Name,
    string? Status,
    int? MaxTps,
    long? DailyQuota
);
