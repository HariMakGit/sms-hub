using Microsoft.EntityFrameworkCore;
using System.ComponentModel.DataAnnotations.Schema;

namespace NocBackend.Data;

public class NocDbContext(DbContextOptions<NocDbContext> options) : DbContext(options)
{
    public DbSet<CarrierHealthRecord> HealthRecords => Set<CarrierHealthRecord>();
    public DbSet<AlertRule> AlertRules => Set<AlertRule>();
    public DbSet<AlertEvent> AlertEvents => Set<AlertEvent>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<CarrierHealthRecord>().ToTable("noc_health_records");
        b.Entity<AlertRule>().ToTable("noc_alert_rules");
        b.Entity<AlertEvent>().ToTable("noc_alert_events");

        b.Entity<AlertEvent>()
            .HasOne(e => e.Rule)
            .WithMany()
            .HasForeignKey(e => e.RuleId);
    }
}

[Table("noc_health_records")]
public class CarrierHealthRecord
{
    public int Id { get; set; }
    public string CarrierId { get; set; } = "";
    public int HealthScore { get; set; }
    public decimal DeliveryRate { get; set; }
    public int AvgLatencyMs { get; set; }
    public decimal ErrorRate { get; set; }
    public DateTime SampledAt { get; set; }
}

public enum AlertOperator { GreaterThan, LessThan }
public enum AlertSeverity { Info, Warning, Critical }

[Table("noc_alert_rules")]
public class AlertRule
{
    public int Id { get; set; }
    public string? CarrierId { get; set; }
    public string MetricName { get; set; } = "";
    public AlertOperator Operator { get; set; }
    public decimal Threshold { get; set; }
    public AlertSeverity Severity { get; set; }
    public string Description { get; set; } = "";
    public bool Active { get; set; } = true;
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
}

[Table("noc_alert_events")]
public class AlertEvent
{
    public int Id { get; set; }
    public int RuleId { get; set; }
    public AlertRule Rule { get; set; } = null!;
    public string CarrierId { get; set; } = "";
    public decimal MetricValue { get; set; }
    public DateTime FiredAt { get; set; }
    public DateTime? ResolvedAt { get; set; }
}
