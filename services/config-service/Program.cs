using System.Text.Json;
using ConfigService.Data;
using ConfigService.Endpoints;
using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Infrastructure;
using Microsoft.EntityFrameworkCore.Storage;

var builder = WebApplication.CreateBuilder(args);

var connStr = Environment.GetEnvironmentVariable("DB_DSN")
    ?? builder.Configuration.GetConnectionString("DefaultConnection")
    ?? throw new InvalidOperationException("DB_DSN environment variable or DefaultConnection connection string is required");

builder.Services.AddDbContext<ConfigDbContext>(opt => opt.UseNpgsql(connStr));

// snake_case for consistency with Go services; IgnoreCycles for EF nav-property roundtrips.
builder.Services.ConfigureHttpJsonOptions(opt =>
{
    opt.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower;
    opt.SerializerOptions.ReferenceHandler =
        System.Text.Json.Serialization.ReferenceHandler.IgnoreCycles;
});

var app = builder.Build();

await WaitForDatabaseAsync(app);

app.MapGet("/health", () => Results.Ok());
app.MapCarrierEndpoints();
app.MapRouteEndpoints();
app.MapTenantEndpoints();

app.Run();

static async Task WaitForDatabaseAsync(WebApplication app)
{
    const int maxAttempts = 30;
    using var scope = app.Services.CreateScope();
    var db = scope.ServiceProvider.GetRequiredService<ConfigDbContext>();

    for (int i = 1; i <= maxAttempts; i++)
    {
        try
        {
            await db.Database.EnsureCreatedAsync();
            // EnsureCreatedAsync skips table creation if the database already has tables
            // (e.g. from other services). Explicitly create any missing tables.
            var creator = db.Database.GetService<IRelationalDatabaseCreator>();
            await creator.CreateTablesAsync();
            app.Logger.LogInformation("PostgreSQL ready");
            return;
        }
        catch (Npgsql.PostgresException ex) when (ex.SqlState == "42P07")
        {
            // 42P07 = duplicate_table: our tables already exist, that's fine.
            app.Logger.LogInformation("PostgreSQL ready (schema already exists)");
            return;
        }
        catch (Exception ex)
        {
            app.Logger.LogWarning("PostgreSQL not ready (attempt {Attempt}/{Max}): {Error}", i, maxAttempts, ex.Message);
            await Task.Delay(3000);
        }
    }

    app.Logger.LogError("Could not connect to PostgreSQL after {Max} attempts", maxAttempts);
    Environment.Exit(1);
}
