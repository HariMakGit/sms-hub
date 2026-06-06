using ComplianceEngine.Data;
using ComplianceEngine.Services;
using Microsoft.AspNetCore.Http.Json;
using Microsoft.EntityFrameworkCore;
using System.Text.Json;

var builder = WebApplication.CreateBuilder(args);

builder.Services.Configure<JsonOptions>(o =>
    o.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower);

var dbDsn = Environment.GetEnvironmentVariable("DB_DSN")
    ?? "Host=localhost;Database=smshub_dev;Username=postgres;Password=dev_password";

builder.Services.AddDbContext<ComplianceDbContext>(o => o.UseNpgsql(dbDsn));
builder.Services.AddScoped<ComplianceChecker>();

var app = builder.Build();

// DB retry + EnsureCreated
using (var scope = app.Services.CreateScope())
{
    var db = scope.ServiceProvider.GetRequiredService<ComplianceDbContext>();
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

// ── DNC ─────────────────────────────────────────────────────────────────────

app.MapPost("/api/compliance/dnc", async (DncEntry entry, ComplianceDbContext db) =>
{
    entry.Id = 0;
    entry.AddedAt = DateTime.UtcNow;
    db.DncEntries.Add(entry);
    await db.SaveChangesAsync();
    return Results.Created($"/api/compliance/dnc/{entry.Id}", entry);
});

app.MapDelete("/api/compliance/dnc/{msisdn}", async (string msisdn, string? tenant_id, ComplianceDbContext db) =>
{
    var entries = db.DncEntries.Where(e => e.Msisdn == msisdn);
    if (tenant_id != null) entries = entries.Where(e => e.TenantId == tenant_id);
    db.DncEntries.RemoveRange(await entries.ToListAsync());
    await db.SaveChangesAsync();
    return Results.NoContent();
});

app.MapGet("/api/compliance/dnc", async (string? tenant_id, int page, int per_page, ComplianceDbContext db) =>
{
    if (per_page <= 0) per_page = 50;
    if (page <= 0) page = 1;
    var q = db.DncEntries.AsQueryable();
    if (tenant_id != null) q = q.Where(e => e.TenantId == tenant_id);
    var total = await q.CountAsync();
    var items = await q.OrderByDescending(e => e.AddedAt).Skip((page - 1) * per_page).Take(per_page).ToListAsync();
    return Results.Ok(new { total, items });
});

app.MapPost("/api/compliance/dnc/check", async (CheckRequest req, ComplianceChecker checker) =>
{
    var (onDnc, reason) = await checker.IsOnDncAsync(req.Msisdn, req.TenantId);
    return Results.Ok(new { on_dnc = onDnc, reason });
});

// ── Quiet Hours ──────────────────────────────────────────────────────────────

app.MapGet("/api/compliance/quiet-hours", async (string? tenant_id, ComplianceDbContext db) =>
{
    var q = db.QuietHoursRules.AsQueryable();
    if (tenant_id != null) q = q.Where(r => r.TenantId == tenant_id);
    return Results.Ok(await q.ToListAsync());
});

app.MapPost("/api/compliance/quiet-hours", async (QuietHoursRule rule, ComplianceDbContext db) =>
{
    var existing = await db.QuietHoursRules
        .FirstOrDefaultAsync(r => r.TenantId == rule.TenantId && r.CountryCode == rule.CountryCode);
    if (existing != null)
    {
        existing.StartHour = rule.StartHour;
        existing.EndHour = rule.EndHour;
        existing.TimeZone = rule.TimeZone;
        existing.Active = true;
        await db.SaveChangesAsync();
        return Results.Ok(existing);
    }
    rule.Id = 0;
    rule.CreatedAt = DateTime.UtcNow;
    db.QuietHoursRules.Add(rule);
    await db.SaveChangesAsync();
    return Results.Created($"/api/compliance/quiet-hours/{rule.Id}", rule);
});

app.MapDelete("/api/compliance/quiet-hours/{id:int}", async (int id, ComplianceDbContext db) =>
{
    var rule = await db.QuietHoursRules.FindAsync(id);
    if (rule is null) return Results.NotFound();
    rule.Active = false;
    await db.SaveChangesAsync();
    return Results.NoContent();
});

app.MapPost("/api/compliance/quiet-hours/check", async (QuietHoursCheckRequest req, ComplianceChecker checker) =>
{
    var inQuiet = await checker.IsQuietHoursAsync(req.TenantId, req.CountryCode, DateTime.UtcNow);
    return Results.Ok(new { in_quiet_hours = inQuiet });
});

// ── 10DLC ────────────────────────────────────────────────────────────────────

app.MapGet("/api/compliance/10dlc/campaigns", async (string? tenant_id, string? status, ComplianceDbContext db) =>
{
    var q = db.Campaigns10DLC.AsQueryable();
    if (tenant_id != null) q = q.Where(c => c.TenantId == tenant_id);
    return Results.Ok(await q.OrderByDescending(c => c.SubmittedAt).ToListAsync());
});

app.MapPost("/api/compliance/10dlc/campaigns", async (Campaign10DLC campaign, ComplianceDbContext db) =>
{
    campaign.Id = 0;
    campaign.SubmittedAt = DateTime.UtcNow;
    campaign.Status = Campaign10DLCStatus.Pending;
    db.Campaigns10DLC.Add(campaign);
    await db.SaveChangesAsync();
    return Results.Created($"/api/compliance/10dlc/campaigns/{campaign.Id}", campaign);
});

app.MapPut("/api/compliance/10dlc/campaigns/{id:int}/status", async (int id, StatusUpdate req, ComplianceDbContext db) =>
{
    var c = await db.Campaigns10DLC.FindAsync(id);
    if (c is null) return Results.NotFound();
    c.Status = Enum.Parse<Campaign10DLCStatus>(req.Status, true);
    c.ReviewedAt = DateTime.UtcNow;
    c.Notes = req.Notes;
    await db.SaveChangesAsync();
    return Results.Ok(c);
});

// ── GDPR ─────────────────────────────────────────────────────────────────────

app.MapPost("/api/compliance/gdpr/requests", async (GdprRequest req, ComplianceDbContext db) =>
{
    req.Id = 0;
    req.RequestedAt = DateTime.UtcNow;
    req.Status = GdprRequestStatus.Pending;
    db.GdprRequests.Add(req);
    await db.SaveChangesAsync();
    return Results.Created($"/api/compliance/gdpr/requests/{req.Id}", req);
});

app.MapGet("/api/compliance/gdpr/requests", async (string? tenant_id, string? status, ComplianceDbContext db) =>
{
    var q = db.GdprRequests.AsQueryable();
    if (tenant_id != null) q = q.Where(r => r.TenantId == tenant_id);
    return Results.Ok(await q.OrderByDescending(r => r.RequestedAt).ToListAsync());
});

app.MapPut("/api/compliance/gdpr/requests/{id:int}/complete", async (int id, CompleteRequest req, ComplianceDbContext db) =>
{
    var r = await db.GdprRequests.FindAsync(id);
    if (r is null) return Results.NotFound();
    r.Status = GdprRequestStatus.Completed;
    r.CompletedAt = DateTime.UtcNow;
    r.Notes = req.Notes;
    await db.SaveChangesAsync();
    return Results.Ok(r);
});

// ── Compliance Check ─────────────────────────────────────────────────────────

app.MapPost("/api/compliance/check", async (MessageCheckRequest req, ComplianceChecker checker) =>
{
    var result = await checker.CheckMessageAsync(req.TenantId, req.DestinationAddr, req.CountryCode, DateTime.UtcNow);
    return Results.Ok(new { allowed = result.Allowed, block_reason = result.BlockReason });
});

app.Run();

// ── DTOs ─────────────────────────────────────────────────────────────────────
record CheckRequest(string Msisdn, string? TenantId);
record QuietHoursCheckRequest(string TenantId, string CountryCode, string? Msisdn);
record StatusUpdate(string Status, string? Notes);
record CompleteRequest(string? Notes);
record MessageCheckRequest(string TenantId, string DestinationAddr, string CountryCode);
