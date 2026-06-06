using BillingApi.Models;
using Microsoft.EntityFrameworkCore;

namespace BillingApi.Data;

public class BillingDbContext(DbContextOptions<BillingDbContext> options) : DbContext(options)
{
    public DbSet<RateCard> RateCards => Set<RateCard>();
    public DbSet<TenantBalance> TenantBalances => Set<TenantBalance>();
    public DbSet<BillingRecord> BillingRecords => Set<BillingRecord>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<RateCard>(e =>
        {
            e.ToTable("billing_rate_cards");
            e.HasKey(r => r.Id);
            e.Property(r => r.TenantId).HasMaxLength(64);
            e.Property(r => r.DestinationPrefix).HasMaxLength(20);
            e.Property(r => r.Currency).HasMaxLength(3);
            e.Property(r => r.RatePerMessage).HasPrecision(18, 8);
        });

        b.Entity<TenantBalance>(e =>
        {
            e.ToTable("billing_tenant_balances");
            e.HasKey(t => t.TenantId);
            e.Property(t => t.TenantId).HasMaxLength(64);
            e.Property(t => t.Currency).HasMaxLength(3);
            e.Property(t => t.Balance).HasPrecision(18, 4);
            e.Property(t => t.CreditLimit).HasPrecision(18, 4);
        });

        b.Entity<BillingRecord>(e =>
        {
            e.ToTable("billing_records");
            e.HasKey(r => r.MessageUuid);
            e.Property(r => r.MessageUuid).HasMaxLength(64);
            e.Property(r => r.TenantId).HasMaxLength(64);
            e.Property(r => r.CarrierId).HasMaxLength(64);
            e.Property(r => r.DestinationAddr).HasMaxLength(32);
            e.Property(r => r.Status).HasMaxLength(20);
            e.Property(r => r.Currency).HasMaxLength(3);
            e.Property(r => r.RatePerMessage).HasPrecision(18, 8);
            e.HasIndex(r => new { r.TenantId, r.BilledAt });
        });
    }

    public override async Task<int> SaveChangesAsync(CancellationToken ct = default)
    {
        var now = DateTime.UtcNow;
        foreach (var entry in ChangeTracker.Entries())
        {
            if (entry.State != EntityState.Modified) continue;
            var prop = entry.Properties.FirstOrDefault(p => p.Metadata.Name == "UpdatedAt");
            if (prop is not null) prop.CurrentValue = now;
        }
        return await base.SaveChangesAsync(ct);
    }
}
