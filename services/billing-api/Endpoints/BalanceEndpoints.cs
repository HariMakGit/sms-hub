using BillingApi.Data;
using BillingApi.Models;
using Microsoft.EntityFrameworkCore;

namespace BillingApi.Endpoints;

public static class BalanceEndpoints
{
    public static void MapBalanceEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/balances");

        g.MapGet("{tenantId}", async (string tenantId, BillingDbContext db) =>
        {
            var b = await db.TenantBalances.FindAsync(tenantId);
            if (b is null)
                return Results.Ok(new TenantBalance { TenantId = tenantId, Balance = 0, Currency = "USD" });
            return Results.Ok(b);
        });

        g.MapPost("{tenantId}/topup", async (string tenantId, TopUpRequest req, BillingDbContext db) =>
        {
            if (req.Amount <= 0)
                return Results.Problem("amount must be > 0", statusCode: 400);

            var currency = req.Currency ?? "USD";

            // Atomic upsert: create balance row if not exists, otherwise add to existing.
            await db.Database.ExecuteSqlAsync(
                $"""
                INSERT INTO billing_tenant_balances (tenant_id, balance, currency, credit_limit, updated_at)
                VALUES ({tenantId}, {req.Amount}, {currency}, 0, NOW())
                ON CONFLICT (tenant_id) DO UPDATE SET
                    balance = billing_tenant_balances.balance + {req.Amount},
                    updated_at = NOW()
                """);

            var balance = await db.TenantBalances.FindAsync(tenantId);
            return Results.Ok(balance);
        });

        g.MapGet("{tenantId}/ledger", async (
            string tenantId,
            BillingDbContext db,
            int page = 1,
            int pageSize = 50) =>
        {
            page = Math.Max(1, page);
            pageSize = Math.Clamp(pageSize, 1, 200);

            var records = await db.BillingRecords
                .Where(r => r.TenantId == tenantId)
                .OrderByDescending(r => r.BilledAt)
                .Skip((page - 1) * pageSize)
                .Take(pageSize)
                .ToListAsync();

            var total = await db.BillingRecords.CountAsync(r => r.TenantId == tenantId);

            return Results.Ok(new { total, page, page_size = pageSize, records });
        });
    }
}

public record TopUpRequest(decimal Amount, string? Currency);
