using Microsoft.EntityFrameworkCore;
using SenderIdManager.Models;

namespace SenderIdManager.Data;

public class SenderIdDbContext(DbContextOptions<SenderIdDbContext> options) : DbContext(options)
{
    public DbSet<SenderId> SenderIds => Set<SenderId>();
    public DbSet<CountryApproval> CountryApprovals => Set<CountryApproval>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<SenderId>(e =>
        {
            e.HasKey(s => s.Id);
            e.Property(s => s.SenderId_)
                .HasColumnName("sender_id")
                .IsRequired()
                .HasMaxLength(11);
            e.Property(s => s.TenantId).IsRequired().HasMaxLength(64);
            e.Property(s => s.Type).HasConversion<string>().HasMaxLength(20);
            e.Property(s => s.Status).HasConversion<string>().HasMaxLength(20);
            e.Property(s => s.Description).HasMaxLength(500);
        });

        b.Entity<CountryApproval>(e =>
        {
            e.HasKey(c => c.Id);
            e.Property(c => c.CountryCode).IsRequired().HasMaxLength(2);
            e.Property(c => c.Status).HasConversion<string>().HasMaxLength(20);
            e.Property(c => c.Notes).HasMaxLength(1000);
            e.HasOne(c => c.SenderIdEntity)
                .WithMany(s => s.CountryApprovals)
                .HasForeignKey(c => c.SenderIdId)
                .OnDelete(DeleteBehavior.Cascade);
        });
    }

    public override async Task<int> SaveChangesAsync(CancellationToken ct = default)
    {
        var now = DateTime.UtcNow;
        foreach (var entry in ChangeTracker.Entries())
        {
            if (entry.State != EntityState.Modified) continue;
            if (entry.Properties.Any(p => p.Metadata.Name == "UpdatedAt"))
                entry.Property("UpdatedAt").CurrentValue = now;
        }
        return await base.SaveChangesAsync(ct);
    }
}
