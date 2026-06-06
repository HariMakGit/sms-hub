using System.Text.Json;
using BillingApi.Data;
using BillingApi.Endpoints;
using BillingApi.Worker;
using Microsoft.EntityFrameworkCore;

var builder = WebApplication.CreateBuilder(args);

var connStr = Environment.GetEnvironmentVariable("DB_DSN")
    ?? builder.Configuration.GetConnectionString("DefaultConnection")
    ?? throw new InvalidOperationException("DB_DSN environment variable or DefaultConnection is required");

// Expose Pulsar + topic config to the hosted service via IConfiguration.
builder.Configuration.AddEnvironmentVariables();

builder.Services.AddDbContext<BillingDbContext>(opt => opt.UseNpgsql(connStr));
builder.Services.AddHostedService<BillingConsumer>();

builder.Services.ConfigureHttpJsonOptions(opt =>
{
    opt.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower;
    opt.SerializerOptions.ReferenceHandler =
        System.Text.Json.Serialization.ReferenceHandler.IgnoreCycles;
});

var app = builder.Build();

await WaitForDatabaseAsync(app);

app.MapGet("/health", () => Results.Ok());
app.MapRateCardEndpoints();
app.MapBalanceEndpoints();
app.MapBillingRecordEndpoints();

app.Run();

static async Task WaitForDatabaseAsync(WebApplication app)
{
    const int maxAttempts = 30;
    using var scope = app.Services.CreateScope();
    var db = scope.ServiceProvider.GetRequiredService<BillingDbContext>();

    for (int i = 1; i <= maxAttempts; i++)
    {
        try
        {
            await db.Database.EnsureCreatedAsync();
            app.Logger.LogInformation("PostgreSQL ready");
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
