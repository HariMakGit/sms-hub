using Microsoft.AspNetCore.Http.Json;
using Microsoft.EntityFrameworkCore;
using RevenueAssurance.Data;
using RevenueAssurance.Services;
using System.Text.Json;

var builder = WebApplication.CreateBuilder(args);

builder.Services.Configure<JsonOptions>(o =>
    o.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower);

var dbDsn = Environment.GetEnvironmentVariable("DB_DSN")
    ?? "Host=localhost;Database=smshub_dev;Username=postgres;Password=dev_password";

builder.Services.AddDbContext<RevenueDbContext>(o => o.UseNpgsql(dbDsn));
builder.Services.AddScoped<ReconciliationService>();

var app = builder.Build();

// DB retry + EnsureCreated (own tables only)
using (var scope = app.Services.CreateScope())
{
    var db = scope.ServiceProvider.GetRequiredService<RevenueDbContext>();
    for (int i = 1; i <= 30; i++)
    {
        try { await db.Database.EnsureCreatedAsync(); break; }
        catch (Exception ex)
        {
            if (i == 30) throw;
            app.Logger.LogWarning("DB not ready ({Attempt}/30): {Msg}", i, ex.Message);
            await Task.Delay(3000);
        }
    }
}

app.MapGet("/health", () => Results.Ok());

// POST /api/revenue-assurance/reconcile — start reconciliation job (async)
app.MapPost("/api/revenue-assurance/reconcile", async (
    ReconcileRequest req, ReconciliationService svc, CancellationToken ct) =>
{
    var periodStart = DateTimeOffset.FromUnixTimeMilliseconds(req.PeriodStartMs).UtcDateTime;
    var periodEnd   = DateTimeOffset.FromUnixTimeMilliseconds(req.PeriodEndMs).UtcDateTime;

    // Fire-and-forget so we can return 202 immediately
    _ = Task.Run(() => svc.RunReconciliationAsync(req.TenantId, periodStart, periodEnd), ct);

    return Results.Accepted();
});

// GET /api/revenue-assurance/runs
app.MapGet("/api/revenue-assurance/runs", async (
    string? tenant_id, string? status, int page, int per_page, RevenueDbContext db) =>
{
    if (per_page <= 0) per_page = 20;
    if (page <= 0) page = 1;
    var q = db.ReconciliationRuns.AsQueryable();
    if (tenant_id != null) q = q.Where(r => r.TenantId == tenant_id);
    var total = await q.CountAsync();
    var items = await q.OrderByDescending(r => r.StartedAt).Skip((page - 1) * per_page).Take(per_page).ToListAsync();
    return Results.Ok(new { total, items });
});

// GET /api/revenue-assurance/runs/{id}
app.MapGet("/api/revenue-assurance/runs/{id:int}", async (int id, RevenueDbContext db) =>
{
    var run = await db.ReconciliationRuns.FindAsync(id);
    return run is null ? Results.NotFound() : Results.Ok(run);
});

// GET /api/revenue-assurance/runs/{id}/discrepancies
app.MapGet("/api/revenue-assurance/runs/{id:int}/discrepancies", async (
    int id, int page, int per_page, RevenueDbContext db) =>
{
    if (per_page <= 0) per_page = 50;
    if (page <= 0) page = 1;
    var total = await db.Discrepancies.CountAsync(d => d.RunId == id);
    var items = await db.Discrepancies
        .Where(d => d.RunId == id)
        .OrderBy(d => d.Id)
        .Skip((page - 1) * per_page)
        .Take(per_page)
        .ToListAsync();
    return Results.Ok(new { total, items });
});

// GET /api/revenue-assurance/summary
app.MapGet("/api/revenue-assurance/summary", async (RevenueDbContext db) =>
{
    var since = DateTime.UtcNow.AddDays(-30);
    var summary = await db.ReconciliationRuns
        .Where(r => r.StartedAt >= since)
        .GroupBy(r => r.TenantId)
        .Select(g => new
        {
            tenant_id = g.Key,
            total_runs = g.Count(),
            total_discrepancies = g.Sum(r => r.DiscrepancyCount),
            total_amount_delta = g.Sum(r => r.AmountDelta)
        })
        .ToListAsync();
    return Results.Ok(summary);
});

app.Run();

record ReconcileRequest(string TenantId, long PeriodStartMs, long PeriodEndMs);
