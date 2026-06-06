using ConfigService.Models;
using Microsoft.EntityFrameworkCore;
using Route = ConfigService.Models.Route;

namespace ConfigService.Data;

public class ConfigDbContext(DbContextOptions<ConfigDbContext> options) : DbContext(options)
{
    public DbSet<Carrier> Carriers => Set<Carrier>();
    public DbSet<Route> Routes => Set<Route>();
    public DbSet<Tenant> Tenants => Set<Tenant>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<Carrier>(e =>
        {
            e.HasKey(c => c.Id);
            e.Property(c => c.Name).IsRequired().HasMaxLength(100);
            e.Property(c => c.SmppHost).IsRequired().HasMaxLength(255);
            e.Property(c => c.SystemId).IsRequired().HasMaxLength(16);
            e.Property(c => c.Password).IsRequired().HasMaxLength(64);
            e.HasIndex(c => c.Name).IsUnique();
        });

        b.Entity<Route>(e =>
        {
            e.HasKey(r => r.Id);
            e.Property(r => r.DestinationPrefix).HasMaxLength(20);
            e.Property(r => r.TenantId).HasMaxLength(64);
            e.Property(r => r.Strategy).IsRequired().HasMaxLength(20);
            e.Property(r => r.Currency).HasMaxLength(3);
            e.HasOne(r => r.Carrier).WithMany(c => c.Routes).HasForeignKey(r => r.CarrierId);
        });

        b.Entity<Tenant>(e =>
        {
            e.HasKey(t => t.Id);
            e.Property(t => t.Name).IsRequired().HasMaxLength(100);
            e.Property(t => t.Status).IsRequired().HasMaxLength(20);
            e.HasIndex(t => t.Name).IsUnique();
        });
    }

    public override async Task<int> SaveChangesAsync(CancellationToken ct = default)
    {
        var now = DateTime.UtcNow;
        foreach (var entry in ChangeTracker.Entries())
        {
            if (entry.State != EntityState.Modified) continue;
            entry.Property("UpdatedAt").CurrentValue = now;
        }
        return await base.SaveChangesAsync(ct);
    }
}
