using Microsoft.EntityFrameworkCore;
using System.ComponentModel.DataAnnotations.Schema;

namespace ComplianceEngine.Data;

public class ComplianceDbContext(DbContextOptions<ComplianceDbContext> options) : DbContext(options)
{
    public DbSet<DncEntry> DncEntries => Set<DncEntry>();
    public DbSet<QuietHoursRule> QuietHoursRules => Set<QuietHoursRule>();
    public DbSet<Campaign10DLC> Campaigns10DLC => Set<Campaign10DLC>();
    public DbSet<GdprRequest> GdprRequests => Set<GdprRequest>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<DncEntry>().ToTable("compliance_dnc")
            .HasIndex(e => e.Msisdn);

        b.Entity<QuietHoursRule>().ToTable("compliance_quiet_hours")
            .HasIndex(r => new { r.TenantId, r.CountryCode }).IsUnique();

        b.Entity<Campaign10DLC>().ToTable("compliance_10dlc_campaigns")
            .HasIndex(c => c.CampaignId).IsUnique();

        b.Entity<GdprRequest>().ToTable("compliance_gdpr_requests");
    }
}

public enum DncSource { CustomerOptOut, AdminBlock, PortedOut, Regulatory }

[Table("compliance_dnc")]
public class DncEntry
{
    public int Id { get; set; }
    public string Msisdn { get; set; } = "";
    public string? TenantId { get; set; }
    public string Reason { get; set; } = "";
    public DncSource Source { get; set; }
    public DateTime AddedAt { get; set; } = DateTime.UtcNow;
    public DateTime? ExpiresAt { get; set; }
}

[Table("compliance_quiet_hours")]
public class QuietHoursRule
{
    public int Id { get; set; }
    public string TenantId { get; set; } = "";
    public string CountryCode { get; set; } = "";
    public int StartHour { get; set; }
    public int EndHour { get; set; }
    public string TimeZone { get; set; } = "UTC";
    public bool Active { get; set; } = true;
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
}

public enum CampaignUseCase { Marketing, Transactional, Otp, CustomerCare, TwoFa }
public enum Campaign10DLCStatus { Pending, Approved, Rejected, Suspended }

[Table("compliance_10dlc_campaigns")]
public class Campaign10DLC
{
    public int Id { get; set; }
    public string TenantId { get; set; } = "";
    public string CampaignId { get; set; } = "";
    public CampaignUseCase UseCase { get; set; }
    public Campaign10DLCStatus Status { get; set; } = Campaign10DLCStatus.Pending;
    public string? RegistrationRef { get; set; }
    public DateTime SubmittedAt { get; set; } = DateTime.UtcNow;
    public DateTime? ReviewedAt { get; set; }
    public string? Notes { get; set; }
}

public enum GdprRequestType { Erasure, Access, Portability }
public enum GdprRequestStatus { Pending, Processing, Completed, Failed }

[Table("compliance_gdpr_requests")]
public class GdprRequest
{
    public int Id { get; set; }
    public string TenantId { get; set; } = "";
    public string SubjectMsisdn { get; set; } = "";
    public GdprRequestType RequestType { get; set; }
    public GdprRequestStatus Status { get; set; } = GdprRequestStatus.Pending;
    public DateTime RequestedAt { get; set; } = DateTime.UtcNow;
    public DateTime? CompletedAt { get; set; }
    public string? Notes { get; set; }
}
