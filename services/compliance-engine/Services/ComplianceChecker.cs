using ComplianceEngine.Data;
using Microsoft.EntityFrameworkCore;

namespace ComplianceEngine.Services;

public record ComplianceResult(bool Allowed, string? BlockReason);

public class ComplianceChecker(ComplianceDbContext db)
{
    public async Task<(bool OnDnc, string? Reason)> IsOnDncAsync(
        string msisdn, string? tenantId, CancellationToken ct = default)
    {
        var now = DateTime.UtcNow;
        var entry = await db.DncEntries
            .Where(e => e.Msisdn == msisdn
                && (e.TenantId == null || e.TenantId == tenantId)
                && (e.ExpiresAt == null || e.ExpiresAt > now))
            .OrderBy(e => e.TenantId != null ? 0 : 1) // tenant-specific wins
            .FirstOrDefaultAsync(ct);

        return entry is not null ? (true, entry.Reason) : (false, null);
    }

    public async Task<bool> IsQuietHoursAsync(
        string tenantId, string countryCode, DateTime utcNow, CancellationToken ct = default)
    {
        var rule = await db.QuietHoursRules
            .FirstOrDefaultAsync(r => r.TenantId == tenantId && r.CountryCode == countryCode && r.Active, ct);

        if (rule is null) return false;

        try
        {
            var tz = TimeZoneInfo.FindSystemTimeZoneById(rule.TimeZone);
            var local = TimeZoneInfo.ConvertTimeFromUtc(utcNow, tz);
            var hour = local.Hour;
            // Outside window [StartHour, EndHour) is quiet
            return hour < rule.StartHour || hour >= rule.EndHour;
        }
        catch
        {
            return false;
        }
    }

    public async Task<ComplianceResult> CheckMessageAsync(
        string tenantId, string msisdn, string countryCode, DateTime utcNow, CancellationToken ct = default)
    {
        var (onDnc, dncReason) = await IsOnDncAsync(msisdn, tenantId, ct);
        if (onDnc) return new ComplianceResult(false, $"dnc:{dncReason}");

        var quiet = await IsQuietHoursAsync(tenantId, countryCode, utcNow, ct);
        if (quiet) return new ComplianceResult(false, "quiet_hours");

        return new ComplianceResult(true, null);
    }
}
