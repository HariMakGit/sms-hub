using AnalyticsApi.Data;
using Microsoft.EntityFrameworkCore;

namespace AnalyticsApi.Endpoints;

// ---------------------------------------------------------------------------
// Response DTOs
// ---------------------------------------------------------------------------

public record SummaryDto(long Total, long Delivered, long Failed, long Submitted, double DeliveryRate);
public record TrafficBucketDto(long BucketStartMs, long Count, long Delivered, long Failed);
public record CarrierStatsDto(string CarrierId, long Count, long Delivered, long Failed);
public record DestinationStatsDto(string DestinationAddr, long Count);

// ---------------------------------------------------------------------------
// Internal projection types used by SqlQueryRaw
// ---------------------------------------------------------------------------

file class SummaryRow
{
    public long Total { get; set; }
    public long Delivered { get; set; }
    public long Failed { get; set; }
    public long Submitted { get; set; }
}

file class TrafficRow
{
    public long BucketStartMs { get; set; }
    public long Count { get; set; }
    public long Delivered { get; set; }
    public long Failed { get; set; }
}

file class CarrierRow
{
    public string CarrierId { get; set; } = "";
    public long Count { get; set; }
    public long Delivered { get; set; }
    public long Failed { get; set; }
}

file class DestinationRow
{
    public string DestinationAddr { get; set; } = "";
    public long Count { get; set; }
}

// ---------------------------------------------------------------------------
// Extension method that registers all analytics endpoints
// ---------------------------------------------------------------------------

public static class AnalyticsEndpoints
{
    public static void MapAnalyticsEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/analytics");

        // GET /api/analytics/summary
        g.MapGet("/summary", async (
            string? tenant_id,
            long? from_ms,
            long? to_ms,
            AnalyticsDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(tenant_id))
                return Results.BadRequest(new { error = "tenant_id is required" });

            long fromMs = from_ms ?? 0;
            long toMs   = to_ms   ?? DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();

            var rows = await db.Database
                .SqlQueryRaw<SummaryRow>(
                    """
                    SELECT
                        COUNT(*)                                                              AS "Total",
                        SUM(CASE WHEN status = 'DELIVRD' THEN 1 ELSE 0 END)                  AS "Delivered",
                        SUM(CASE WHEN status IN ('UNDELIV','EXPIRED') THEN 1 ELSE 0 END)     AS "Failed",
                        SUM(CASE WHEN status = 'SUBMITTED' THEN 1 ELSE 0 END)                AS "Submitted"
                    FROM cdrs
                    WHERE tenant_id = {0}
                      AND submitted_at_ms BETWEEN {1} AND {2}
                    """,
                    tenant_id, fromMs, toMs)
                .ToListAsync();

            var r = rows.FirstOrDefault() ?? new SummaryRow();
            double rate = r.Total > 0 ? Math.Round((double)r.Delivered / r.Total * 100, 2) : 0;
            return Results.Ok(new SummaryDto(r.Total, r.Delivered, r.Failed, r.Submitted, rate));
        });

        // GET /api/analytics/traffic
        g.MapGet("/traffic", async (
            string? tenant_id,
            long? from_ms,
            long? to_ms,
            string? bucket,
            AnalyticsDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(tenant_id))
                return Results.BadRequest(new { error = "tenant_id is required" });

            long fromMs = from_ms ?? 0;
            long toMs   = to_ms   ?? DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();

            string truncUnit = (bucket ?? "hour").ToLowerInvariant() switch
            {
                "day"  => "day",
                "week" => "week",
                _      => "hour",
            };

            // Build the date_trunc call safely — truncUnit comes from a whitelist above.
            string sql = $"""
                SELECT
                    (EXTRACT(EPOCH FROM date_trunc('{truncUnit}', to_timestamp(submitted_at_ms / 1000.0))) * 1000)::bigint AS "BucketStartMs",
                    COUNT(*)                                                              AS "Count",
                    SUM(CASE WHEN status = 'DELIVRD' THEN 1 ELSE 0 END)                  AS "Delivered",
                    SUM(CASE WHEN status IN ('UNDELIV','EXPIRED') THEN 1 ELSE 0 END)     AS "Failed"
                FROM cdrs
                WHERE tenant_id = {{0}}
                  AND submitted_at_ms BETWEEN {{1}} AND {{2}}
                GROUP BY 1
                ORDER BY 1
                """;

            var rows = await db.Database
                .SqlQueryRaw<TrafficRow>(sql, tenant_id, fromMs, toMs)
                .ToListAsync();

            var result = rows.Select(r => new TrafficBucketDto(r.BucketStartMs, r.Count, r.Delivered, r.Failed));
            return Results.Ok(result);
        });

        // GET /api/analytics/carriers
        g.MapGet("/carriers", async (
            string? tenant_id,
            long? from_ms,
            long? to_ms,
            AnalyticsDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(tenant_id))
                return Results.BadRequest(new { error = "tenant_id is required" });

            long fromMs = from_ms ?? 0;
            long toMs   = to_ms   ?? DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();

            var rows = await db.Database
                .SqlQueryRaw<CarrierRow>(
                    """
                    SELECT
                        carrier_id                                                            AS "CarrierId",
                        COUNT(*)                                                              AS "Count",
                        SUM(CASE WHEN status = 'DELIVRD' THEN 1 ELSE 0 END)                  AS "Delivered",
                        SUM(CASE WHEN status IN ('UNDELIV','EXPIRED') THEN 1 ELSE 0 END)     AS "Failed"
                    FROM cdrs
                    WHERE tenant_id = {0}
                      AND submitted_at_ms BETWEEN {1} AND {2}
                    GROUP BY carrier_id
                    ORDER BY "Count" DESC
                    """,
                    tenant_id, fromMs, toMs)
                .ToListAsync();

            var result = rows.Select(r => new CarrierStatsDto(r.CarrierId, r.Count, r.Delivered, r.Failed));
            return Results.Ok(result);
        });

        // GET /api/analytics/top-destinations
        g.MapGet("/top-destinations", async (
            string? tenant_id,
            long? from_ms,
            long? to_ms,
            int? limit,
            AnalyticsDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(tenant_id))
                return Results.BadRequest(new { error = "tenant_id is required" });

            long fromMs   = from_ms ?? 0;
            long toMs     = to_ms   ?? DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();
            int  topLimit = Math.Clamp(limit ?? 10, 1, 1000);

            var rows = await db.Database
                .SqlQueryRaw<DestinationRow>(
                    """
                    SELECT
                        destination_addr   AS "DestinationAddr",
                        COUNT(*)           AS "Count"
                    FROM cdrs
                    WHERE tenant_id = {0}
                      AND submitted_at_ms BETWEEN {1} AND {2}
                    GROUP BY destination_addr
                    ORDER BY "Count" DESC
                    LIMIT {3}
                    """,
                    tenant_id, fromMs, toMs, topLimit)
                .ToListAsync();

            var result = rows.Select(r => new DestinationStatsDto(r.DestinationAddr, r.Count));
            return Results.Ok(result);
        });
    }
}
