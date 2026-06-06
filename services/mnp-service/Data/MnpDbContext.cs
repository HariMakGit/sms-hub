using Microsoft.EntityFrameworkCore;
using MnpService.Models;

namespace MnpService.Data;

public class MnpDbContext(DbContextOptions<MnpDbContext> options) : DbContext(options)
{
    public DbSet<MnpRecord> MnpRecords => Set<MnpRecord>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<MnpRecord>(e =>
        {
            e.HasKey(m => m.Msisdn);
            e.Property(m => m.Msisdn).HasMaxLength(20).IsRequired();
            e.Property(m => m.Mcc).HasMaxLength(3).IsRequired();
            e.Property(m => m.Mnc).HasMaxLength(3).IsRequired();
            e.Property(m => m.NetworkName).HasMaxLength(100).IsRequired();
            e.Property(m => m.CountryCode).HasMaxLength(2).IsRequired();
            e.Property(m => m.Source).HasMaxLength(20).IsRequired();
            e.HasIndex(m => m.CountryCode);
        });
    }
}
