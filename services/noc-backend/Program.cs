using Microsoft.AspNetCore.Http.Json;
using Microsoft.EntityFrameworkCore;
using NocBackend.Data;
using NocBackend.Hubs;
using NocBackend.Services;
using System.Text.Json;

var builder = WebApplication.CreateBuilder(args);

builder.Services.Configure<JsonOptions>(o =>
    o.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower);

var dbDsn = Environment.GetEnvironmentVariable("DB_DSN")
    ?? "Host=localhost;Database=smshub_dev;Username=postgres;Password=dev_password";

builder.Services.AddDbContext<NocDbContext>(o => o.UseNpgsql(dbDsn));
builder.Services.AddSignalR();
builder.Services.AddHostedService<HealthPoller>();

var app = builder.Build();

// DB retry + EnsureCreated
using (var scope = app.Services.CreateScope())
{
    var db = scope.ServiceProvider.GetRequiredService<NocDbContext>();
    for (int i = 1; i <= 30; i++)
    {
        try
        {
            await db.Database.EnsureCreatedAsync();
            break;
        }
        catch (Exception ex)
        {
            if (i == 30) throw;
            app.Logger.LogWarning("DB not ready ({Attempt}/30): {Msg}", i, ex.Message);
            await Task.Delay(3000);
        }
    }
}

app.MapHub<NocHub>("/hubs/noc");

app.MapGet("/health", () => Results.Ok());

// GET /api/noc/carriers — latest health record per carrier
app.MapGet("/api/noc/carriers", async (NocDbContext db) =>
{
    var records = await db.HealthRecords
        .GroupBy(r => r.CarrierId)
        .Select(g => g.OrderByDescending(r => r.SampledAt).First())
        .ToListAsync();
    return Results.Ok(records);
});

// GET /api/noc/carriers/{carrierId}/health — last 100 records
app.MapGet("/api/noc/carriers/{carrierId}/health", async (string carrierId, NocDbContext db) =>
{
    var records = await db.HealthRecords
        .Where(r => r.CarrierId == carrierId)
        .OrderByDescending(r => r.SampledAt)
        .Take(100)
        .ToListAsync();
    return Results.Ok(records);
});

// GET /api/noc/alert-rules
app.MapGet("/api/noc/alert-rules", async (string? carrier_id, bool? active, NocDbContext db) =>
{
    var q = db.AlertRules.AsQueryable();
    if (carrier_id != null) q = q.Where(r => r.CarrierId == carrier_id);
    if (active.HasValue) q = q.Where(r => r.Active == active.Value);
    return Results.Ok(await q.OrderByDescending(r => r.CreatedAt).ToListAsync());
});

// POST /api/noc/alert-rules
app.MapPost("/api/noc/alert-rules", async (NocBackend.Data.AlertRule rule, NocDbContext db) =>
{
    rule.Id = 0;
    rule.CreatedAt = DateTime.UtcNow;
    db.AlertRules.Add(rule);
    await db.SaveChangesAsync();
    return Results.Created($"/api/noc/alert-rules/{rule.Id}", rule);
});

// PUT /api/noc/alert-rules/{id}
app.MapPut("/api/noc/alert-rules/{id}", async (int id, NocBackend.Data.AlertRule updated, NocDbContext db) =>
{
    var rule = await db.AlertRules.FindAsync(id);
    if (rule is null) return Results.NotFound();
    rule.Active = updated.Active;
    rule.Threshold = updated.Threshold;
    rule.Description = updated.Description;
    await db.SaveChangesAsync();
    return Results.Ok(rule);
});

// DELETE /api/noc/alert-rules/{id}
app.MapDelete("/api/noc/alert-rules/{id}", async (int id, NocDbContext db) =>
{
    var rule = await db.AlertRules.FindAsync(id);
    if (rule is null) return Results.NotFound();
    rule.Active = false;
    await db.SaveChangesAsync();
    return Results.NoContent();
});

// GET /api/noc/alert-events
app.MapGet("/api/noc/alert-events", async (string? carrier_id, bool? resolved, NocDbContext db) =>
{
    var q = db.AlertEvents.Include(e => e.Rule).AsQueryable();
    if (carrier_id != null) q = q.Where(e => e.CarrierId == carrier_id);
    if (resolved.HasValue)
        q = resolved.Value ? q.Where(e => e.ResolvedAt != null) : q.Where(e => e.ResolvedAt == null);
    return Results.Ok(await q.OrderByDescending(e => e.FiredAt).Take(200).ToListAsync());
});

app.Run();
