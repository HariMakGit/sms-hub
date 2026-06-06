using Microsoft.EntityFrameworkCore;
using PaymentService.Models;

namespace PaymentService.Data;

public class PaymentDbContext(DbContextOptions<PaymentDbContext> options) : DbContext(options)
{
    public DbSet<PaymentTransaction> PaymentTransactions => Set<PaymentTransaction>();
    public DbSet<AutoTopUpRule> AutoTopUpRules => Set<AutoTopUpRule>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<PaymentTransaction>(e =>
        {
            e.ToTable("payment_transactions");
            e.HasKey(x => x.Id);
            e.Property(x => x.TenantId).HasMaxLength(64);
            e.Property(x => x.Currency).HasMaxLength(3);
            e.Property(x => x.Status).HasMaxLength(32);
            e.Property(x => x.Provider).HasMaxLength(32);
            e.Property(x => x.ProviderTxId).HasMaxLength(256);
            e.Property(x => x.Amount).HasPrecision(18, 4);
            e.HasIndex(x => x.ProviderTxId).IsUnique().HasFilter("provider_tx_id IS NOT NULL");
            e.HasIndex(x => new { x.TenantId, x.CreatedAt });
        });

        b.Entity<AutoTopUpRule>(e =>
        {
            e.ToTable("payment_auto_topup_rules");
            e.HasKey(x => x.Id);
            e.Property(x => x.TenantId).HasMaxLength(64);
            e.Property(x => x.Currency).HasMaxLength(3);
            e.Property(x => x.ThresholdAmount).HasPrecision(18, 4);
            e.Property(x => x.TopUpAmount).HasPrecision(18, 4);
            e.HasIndex(x => x.TenantId).IsUnique();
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
