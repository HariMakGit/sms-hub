using System.Text.Json;
using Microsoft.EntityFrameworkCore;
using SenderIdManager.Data;
using SenderIdManager.Endpoints;

var builder = WebApplication.CreateBuilder(args);

var connStr = Environment.GetEnvironmentVariable("DB_DSN")
    ?? builder.Configuration.GetConnectionString("DefaultConnection")
    ?? throw new InvalidOperationException("DB_DSN environment variable or DefaultConnection connection string is required");

builder.Services.AddDbContext<SenderIdDbContext>(opt => opt.UseNpgsql(connStr));

builder.Services.ConfigureHttpJsonOptions(opt =>
{
    opt.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower;
    opt.SerializerOptions.ReferenceHandler =
        System.Text.Json.Serialization.ReferenceHandler.IgnoreCycles;
});

var app = builder.Build();

await WaitForDatabaseAsync(app);

app.MapGet("/health", () => Results.Ok());
app.MapSenderIdEndpoints();

await app.RunAsync();

static async Task WaitForDatabaseAsync(WebApplication app)
{
    const int maxAttempts = 30;

    for (int i = 1; i <= maxAttempts; i++)
    {
        try
        {
            using var scope = app.Services.CreateScope();
            var db = scope.ServiceProvider.GetRequiredService<SenderIdDbContext>();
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
