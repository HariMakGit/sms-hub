using Microsoft.EntityFrameworkCore;

namespace AnalyticsApi.Data;

/// <summary>
/// Read-only EF Core context for the cdrs table.
/// No DbSets are exposed — all queries use raw SQL via Database.SqlQueryRaw.
/// </summary>
public class AnalyticsDbContext(DbContextOptions<AnalyticsDbContext> options) : DbContext(options)
{
    protected override void OnModelCreating(ModelBuilder modelBuilder)
    {
        // No entity mappings — raw SQL only.
    }
}
