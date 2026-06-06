using BillingApi.Data;
using Microsoft.EntityFrameworkCore;

namespace BillingApi.Endpoints;

public static class BillingRecordEndpoints
{
    public static void MapBillingRecordEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/billing-records");

        g.MapGet("", async (
            BillingDbContext db,
            string? tenantId,
            string? status,
            int page = 1,
            int pageSize = 50) =>
        {
            page = Math.Max(1, page);
            pageSize = Math.Clamp(pageSize, 1, 200);

            var q = db.BillingRecords.AsQueryable();
            if (tenantId is not null) q = q.Where(r => r.TenantId == tenantId);
            if (status is not null) q = q.Where(r => r.Status == status);

            var total = await q.CountAsync();
            var records = await q
                .OrderByDescending(r => r.BilledAt)
                .Skip((page - 1) * pageSize)
                .Take(pageSize)
                .ToListAsync();

            return Results.Ok(new { total, page, page_size = pageSize, records });
        });

        g.MapGet("{messageUuid}", async (string messageUuid, BillingDbContext db) =>
            await db.BillingRecords.FindAsync(messageUuid) is { } r
                ? Results.Ok(r)
                : Results.NotFound());
    }
}
