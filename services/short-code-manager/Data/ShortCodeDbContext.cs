using Microsoft.EntityFrameworkCore;
using ShortCodeManager.Models;

namespace ShortCodeManager.Data;

public class ShortCodeDbContext(DbContextOptions<ShortCodeDbContext> options) : DbContext(options)
{
    public DbSet<ShortCode> ShortCodes => Set<ShortCode>();
    public DbSet<Keyword> Keywords => Set<Keyword>();
    public DbSet<MoRoute> MoRoutes => Set<MoRoute>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<ShortCode>(e =>
        {
            e.HasKey(s => s.Id);
            e.Property(s => s.TenantId).IsRequired().HasMaxLength(64);
            e.Property(s => s.Code).IsRequired().HasMaxLength(20);
            e.Property(s => s.CountryCode).IsRequired().HasMaxLength(2);
            e.Property(s => s.Type).IsRequired().HasMaxLength(20);
            e.Property(s => s.Status).IsRequired().HasMaxLength(20);
            e.Property(s => s.Description).HasMaxLength(500);
            e.HasMany(s => s.Keywords).WithOne(k => k.ShortCode).HasForeignKey(k => k.ShortCodeId).OnDelete(DeleteBehavior.Cascade);
            e.HasMany(s => s.MoRoutes).WithOne(r => r.ShortCode).HasForeignKey(r => r.ShortCodeId).OnDelete(DeleteBehavior.Cascade);
        });

        b.Entity<Keyword>(e =>
        {
            e.HasKey(k => k.Id);
            e.Property(k => k.Word).IsRequired().HasMaxLength(100);
            e.Property(k => k.Action).IsRequired().HasMaxLength(20);
            e.Property(k => k.ResponseText).HasMaxLength(1000);
            e.Property(k => k.WebhookUrl).HasMaxLength(500);
        });

        b.Entity<MoRoute>(e =>
        {
            e.HasKey(r => r.Id);
            e.Property(r => r.TenantId).IsRequired().HasMaxLength(64);
            e.Property(r => r.WebhookUrl).IsRequired().HasMaxLength(500);
        });
    }

    public override async Task<int> SaveChangesAsync(CancellationToken ct = default)
    {
        var now = DateTime.UtcNow;
        foreach (var entry in ChangeTracker.Entries())
        {
            if (entry.State != EntityState.Modified) continue;
            if (entry.Metadata.FindProperty("UpdatedAt") is not null)
                entry.Property("UpdatedAt").CurrentValue = now;
        }
        return await base.SaveChangesAsync(ct);
    }
}
