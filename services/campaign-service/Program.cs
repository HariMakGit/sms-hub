using System.Text.Json;
using CampaignService.Data;
using CampaignService.Endpoints;
using CampaignService.Services;
using Microsoft.EntityFrameworkCore;

var builder = WebApplication.CreateBuilder(args);

builder.Configuration.AddEnvironmentVariables();

var connStr = Environment.GetEnvironmentVariable("DB_DSN")
    ?? builder.Configuration.GetConnectionString("DefaultConnection")
    ?? throw new InvalidOperationException("DB_DSN environment variable or DefaultConnection is required");

builder.Services.AddDbContext<CampaignDbContext>(opt => opt.UseNpgsql(connStr));
builder.Services.AddHostedService<CampaignDispatcher>();

builder.Services.ConfigureHttpJsonOptions(opt =>
{
    opt.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower;
    opt.SerializerOptions.ReferenceHandler =
        System.Text.Json.Serialization.ReferenceHandler.IgnoreCycles;
});

var app = builder.Build();

await WaitForDatabaseAsync(app);

app.MapGet("/health", () => Results.Ok());
app.MapContactListEndpoints();
app.MapTemplateEndpoints();
app.MapCampaignEndpoints();

await app.RunAsync();

static async Task WaitForDatabaseAsync(WebApplication app)
{
    const int maxAttempts = 30;
    using var scope = app.Services.CreateScope();
    var db = scope.ServiceProvider.GetRequiredService<CampaignDbContext>();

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
