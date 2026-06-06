using Microsoft.EntityFrameworkCore;
using System.ComponentModel.DataAnnotations.Schema;

namespace RevenueAssurance.Data;

public class RevenueDbContext(DbContextOptions<RevenueDbContext> options) : DbContext(options)
{
    public DbSet<ReconciliationRun> ReconciliationRuns => Set<ReconciliationRun>();
    public DbSet<ReconciliationDiscrepancy> Discrepancies => Set<ReconciliationDiscrepancy>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<ReconciliationRun>().ToTable("ra_reconciliation_runs");
        b.Entity<ReconciliationDiscrepancy>().ToTable("ra_reconciliation_discrepancies")
            .HasOne(d => d.Run)
            .WithMany()
            .HasForeignKey(d => d.RunId);
    }
}

public enum RunStatus { Running, Completed, Failed }

[Table("ra_reconciliation_runs")]
public class ReconciliationRun
{
    public int Id { get; set; }
    public string TenantId { get; set; } = "";
    public DateTime PeriodStart { get; set; }
    public DateTime PeriodEnd { get; set; }
    public int CdrCount { get; set; }
    public int BilledCount { get; set; }
    public int DiscrepancyCount { get; set; }
    public decimal TotalCdrAmount { get; set; }
    public decimal TotalBilledAmount { get; set; }
    public decimal AmountDelta { get; set; }
    public RunStatus Status { get; set; } = RunStatus.Running;
    public DateTime StartedAt { get; set; } = DateTime.UtcNow;
    public DateTime? CompletedAt { get; set; }
    public string? Notes { get; set; }
}

public enum DiscrepancyType { MissingBilling, AmountMismatch, ExtraBilling }

[Table("ra_reconciliation_discrepancies")]
public class ReconciliationDiscrepancy
{
    public int Id { get; set; }
    public int RunId { get; set; }
    public ReconciliationRun Run { get; set; } = null!;
    public string MessageUuid { get; set; } = "";
    public DiscrepancyType Type { get; set; }
    public decimal? CdrAmount { get; set; }
    public decimal? BilledAmount { get; set; }
    public string Notes { get; set; } = "";
    public DateTime DetectedAt { get; set; } = DateTime.UtcNow;
}
