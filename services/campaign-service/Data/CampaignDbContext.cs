using CampaignService.Models;
using Microsoft.EntityFrameworkCore;

namespace CampaignService.Data;

public class CampaignDbContext(DbContextOptions<CampaignDbContext> options) : DbContext(options)
{
    public DbSet<ContactList> ContactLists => Set<ContactList>();
    public DbSet<Contact> Contacts => Set<Contact>();
    public DbSet<MessageTemplate> MessageTemplates => Set<MessageTemplate>();
    public DbSet<Campaign> Campaigns => Set<Campaign>();

    protected override void OnModelCreating(ModelBuilder b)
    {
        b.Entity<ContactList>(e =>
        {
            e.ToTable("campaign_contact_lists");
            e.HasKey(x => x.Id);
            e.Property(x => x.TenantId).HasMaxLength(64);
            e.Property(x => x.Name).HasMaxLength(255);
            e.HasIndex(x => x.TenantId);
            e.HasMany(x => x.Contacts)
             .WithOne(c => c.ContactList)
             .HasForeignKey(c => c.ListId)
             .OnDelete(DeleteBehavior.Cascade);
        });

        b.Entity<Contact>(e =>
        {
            e.ToTable("campaign_contacts");
            e.HasKey(x => x.Id);
            e.Property(x => x.Msisdn).HasMaxLength(32);
            e.Property(x => x.FirstName).HasMaxLength(128);
            e.Property(x => x.LastName).HasMaxLength(128);
            e.HasIndex(x => x.ListId);
        });

        b.Entity<MessageTemplate>(e =>
        {
            e.ToTable("campaign_templates");
            e.HasKey(x => x.Id);
            e.Property(x => x.TenantId).HasMaxLength(64);
            e.Property(x => x.Name).HasMaxLength(255);
            e.HasIndex(x => x.TenantId);
        });

        b.Entity<Campaign>(e =>
        {
            e.ToTable("campaigns");
            e.HasKey(x => x.Id);
            e.Property(x => x.TenantId).HasMaxLength(64);
            e.Property(x => x.Name).HasMaxLength(255);
            e.Property(x => x.Status).HasMaxLength(32);
            e.Property(x => x.SenderID).HasMaxLength(64);
            e.HasIndex(x => new { x.TenantId, x.Status });
            e.HasOne(x => x.ContactList)
             .WithMany()
             .HasForeignKey(x => x.ListId)
             .OnDelete(DeleteBehavior.Restrict);
            e.HasOne(x => x.Template)
             .WithMany()
             .HasForeignKey(x => x.TemplateId)
             .OnDelete(DeleteBehavior.Restrict);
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
