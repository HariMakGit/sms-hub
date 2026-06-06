using Microsoft.EntityFrameworkCore;
using MnpService.Data;
using MnpService.Models;

namespace MnpService.Endpoints;

public static class MnpEndpoints
{
    public static void MapMnpEndpoints(this WebApplication app)
    {
        // ── Single lookup ────────────────────────────────────────────────────────

        app.MapGet("/api/mnp/{msisdn}", async (string msisdn, MnpDbContext db) =>
        {
            var normalised = NormaliseMsisdn(msisdn);
            if (normalised is null)
                return Results.Problem("MSISDN must be numeric (optionally prefixed with +)", statusCode: 400);

            var record = await db.MnpRecords.FindAsync(normalised);
            return record is null ? Results.NotFound() : Results.Ok(ToDto(record));
        });

        // ── Batch lookup ─────────────────────────────────────────────────────────

        app.MapPost("/api/mnp/batch", async (MnpDbContext db, BatchRequest req) =>
        {
            if (req.msisdns is null || req.msisdns.Length == 0)
                return Results.Problem("msisdns array is required", statusCode: 400);
            if (req.msisdns.Length > 1000)
                return Results.Problem("msisdns array must contain 1000 entries or fewer", statusCode: 400);

            var normalised = req.msisdns
                .Select(m => NormaliseMsisdn(m))
                .ToList();

            if (normalised.Any(n => n is null))
                return Results.Problem("One or more MSISDNs are invalid (must be numeric)", statusCode: 400);

            var validMsisdns = normalised.Select(n => n!).ToList();
            var records = await db.MnpRecords
                .Where(r => validMsisdns.Contains(r.Msisdn))
                .ToDictionaryAsync(r => r.Msisdn);

            var results = validMsisdns.Select(m =>
            {
                if (records.TryGetValue(m, out var rec))
                    return new { msisdn = m, found = true, record = (object?)ToDto(rec) };
                return new { msisdn = m, found = false, record = (object?)null };
            }).ToList();

            return Results.Ok(new { results });
        });

        // ── Import / upsert ──────────────────────────────────────────────────────

        app.MapPost("/api/mnp/import", async (MnpDbContext db, ImportRecord[] records) =>
        {
            if (records is null || records.Length == 0)
                return Results.Problem("Request body must be a non-empty array of records", statusCode: 400);

            int imported = 0;
            var now = DateTime.UtcNow;

            foreach (var r in records)
            {
                var normalised = NormaliseMsisdn(r.msisdn ?? "");
                if (normalised is null) continue;

                var existing = await db.MnpRecords.FindAsync(normalised);
                if (existing is null)
                {
                    db.MnpRecords.Add(new MnpRecord
                    {
                        Msisdn = normalised,
                        Mcc = r.mcc ?? "",
                        Mnc = r.mnc ?? "",
                        NetworkName = r.network_name ?? "",
                        CountryCode = (r.country_code ?? "").ToUpperInvariant(),
                        PortedAt = r.ported_at,
                        Source = r.source ?? "import",
                        UpdatedAt = now,
                    });
                }
                else
                {
                    existing.Mcc = r.mcc ?? existing.Mcc;
                    existing.Mnc = r.mnc ?? existing.Mnc;
                    existing.NetworkName = r.network_name ?? existing.NetworkName;
                    existing.CountryCode = r.country_code is not null
                        ? r.country_code.ToUpperInvariant()
                        : existing.CountryCode;
                    if (r.ported_at.HasValue) existing.PortedAt = r.ported_at;
                    existing.Source = r.source ?? existing.Source;
                    existing.UpdatedAt = now;
                }
                imported++;
            }

            await db.SaveChangesAsync();
            return Results.Ok(new { imported });
        });

        // ── Stats ────────────────────────────────────────────────────────────────

        app.MapGet("/api/mnp/stats", async (MnpDbContext db) =>
        {
            var total = await db.MnpRecords.CountAsync();
            var lastUpdated = total > 0
                ? await db.MnpRecords.MaxAsync(r => (DateTime?)r.UpdatedAt)
                : null;

            var countries = await db.MnpRecords
                .GroupBy(r => r.CountryCode)
                .Select(g => new { country_code = g.Key, count = g.Count() })
                .OrderBy(x => x.country_code)
                .ToListAsync();

            return Results.Ok(new
            {
                total_records = total,
                last_updated = lastUpdated,
                countries,
            });
        });
    }

    /// <summary>
    /// Strips leading '+' and all spaces; returns null if the result is not purely numeric.
    /// </summary>
    private static string? NormaliseMsisdn(string raw)
    {
        var cleaned = raw.TrimStart('+').Replace(" ", "");
        if (cleaned.Length == 0) return null;
        foreach (var ch in cleaned)
            if (ch < '0' || ch > '9') return null;
        return cleaned;
    }

    private static object ToDto(MnpRecord r) => new
    {
        msisdn = r.Msisdn,
        mcc = r.Mcc,
        mnc = r.Mnc,
        network_name = r.NetworkName,
        country_code = r.CountryCode,
        ported_at = r.PortedAt,
        source = r.Source,
        updated_at = r.UpdatedAt,
    };
}

public record BatchRequest(string[]? msisdns);

public record ImportRecord(
    string? msisdn,
    string? mcc,
    string? mnc,
    string? network_name,
    string? country_code,
    DateTime? ported_at,
    string? source
);
