using Microsoft.EntityFrameworkCore;
using RevenueAssurance.Data;

namespace RevenueAssurance.Services;

public class ReconciliationService(RevenueDbContext db)
{
    private record CdrRow(string MessageUuid, string TenantId, decimal? CostPerMessage);
    private record BillingRow(string MessageUuid, string TenantId, decimal? RatePerMessage);

    public async Task<ReconciliationRun> RunReconciliationAsync(
        string tenantId, DateTime periodStart, DateTime periodEnd, CancellationToken ct = default)
    {
        var run = new ReconciliationRun
        {
            TenantId = tenantId,
            PeriodStart = periodStart,
            PeriodEnd = periodEnd,
            Status = RunStatus.Running,
            StartedAt = DateTime.UtcNow
        };
        db.ReconciliationRuns.Add(run);
        await db.SaveChangesAsync(ct);

        try
        {
            var startMs = new DateTimeOffset(periodStart).ToUnixTimeMilliseconds();
            var endMs   = new DateTimeOffset(periodEnd).ToUnixTimeMilliseconds();

            var cdrs = await db.Database.SqlQueryRaw<CdrRow>(
                @"SELECT message_uuid, tenant_id, cost_per_message
                    FROM cdrs
                   WHERE tenant_id = {0}
                     AND submitted_at_ms BETWEEN {1} AND {2}
                     AND status = 'DELIVRD'",
                tenantId, startMs, endMs).ToListAsync(ct);

            var billed = await db.Database.SqlQueryRaw<BillingRow>(
                @"SELECT message_uuid, tenant_id, rate_per_message
                    FROM billing_records
                   WHERE tenant_id = {0}
                     AND done_at_ms BETWEEN {1} AND {2}",
                tenantId, startMs, endMs).ToListAsync(ct);

            var billedMap = billed.ToDictionary(b => b.MessageUuid, b => b.RatePerMessage ?? 0m);
            var cdrMap    = cdrs.ToDictionary(c => c.MessageUuid, c => c.CostPerMessage ?? 0m);

            var discrepancies = new List<ReconciliationDiscrepancy>();

            foreach (var cdr in cdrs)
            {
                if (!billedMap.TryGetValue(cdr.MessageUuid, out var billedAmt))
                {
                    discrepancies.Add(new ReconciliationDiscrepancy
                    {
                        RunId = run.Id,
                        MessageUuid = cdr.MessageUuid,
                        Type = DiscrepancyType.MissingBilling,
                        CdrAmount = cdr.CostPerMessage,
                        Notes = "CDR exists but no billing record found"
                    });
                }
                else if (Math.Abs((cdr.CostPerMessage ?? 0m) - billedAmt) > 0.001m)
                {
                    discrepancies.Add(new ReconciliationDiscrepancy
                    {
                        RunId = run.Id,
                        MessageUuid = cdr.MessageUuid,
                        Type = DiscrepancyType.AmountMismatch,
                        CdrAmount = cdr.CostPerMessage,
                        BilledAmount = billedAmt,
                        Notes = $"CDR={cdr.CostPerMessage:F6} Billed={billedAmt:F6}"
                    });
                }
            }

            foreach (var b in billed)
            {
                if (!cdrMap.ContainsKey(b.MessageUuid))
                {
                    discrepancies.Add(new ReconciliationDiscrepancy
                    {
                        RunId = run.Id,
                        MessageUuid = b.MessageUuid,
                        Type = DiscrepancyType.ExtraBilling,
                        BilledAmount = b.RatePerMessage,
                        Notes = "Billing record exists but no matching DELIVRD CDR"
                    });
                }
            }

            if (discrepancies.Count > 0)
                db.Discrepancies.AddRange(discrepancies);

            run.CdrCount = cdrs.Count;
            run.BilledCount = billed.Count;
            run.DiscrepancyCount = discrepancies.Count;
            run.TotalCdrAmount = cdrs.Sum(c => c.CostPerMessage ?? 0m);
            run.TotalBilledAmount = billed.Sum(b => b.RatePerMessage ?? 0m);
            run.AmountDelta = run.TotalBilledAmount - run.TotalCdrAmount;
            run.Status = RunStatus.Completed;
            run.CompletedAt = DateTime.UtcNow;

            await db.SaveChangesAsync(ct);
            return run;
        }
        catch (Exception ex)
        {
            run.Status = RunStatus.Failed;
            run.CompletedAt = DateTime.UtcNow;
            run.Notes = ex.Message;
            await db.SaveChangesAsync(ct);
            throw;
        }
    }
}
