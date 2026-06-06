using Microsoft.AspNetCore.SignalR;
using Microsoft.EntityFrameworkCore;
using NocBackend.Data;
using NocBackend.Hubs;

namespace NocBackend.Services;

public class HealthPoller(
    IServiceScopeFactory scopeFactory,
    IHubContext<NocHub> hub,
    ILogger<HealthPoller> logger) : BackgroundService
{
    // Sample carrier IDs — in production these would be read from config-service.
    private static readonly string[] KnownCarriers = ["carrier-simulator", "carrier-001", "carrier-002"];

    protected override async Task ExecuteAsync(CancellationToken ct)
    {
        while (!ct.IsCancellationRequested)
        {
            await PollAsync(ct);
            await Task.Delay(TimeSpan.FromSeconds(30), ct).ConfigureAwait(false);
        }
    }

    private async Task PollAsync(CancellationToken ct)
    {
        using var scope = scopeFactory.CreateScope();
        var db = scope.ServiceProvider.GetRequiredService<NocDbContext>();

        foreach (var carrierId in KnownCarriers)
        {
            var rng = new Random(carrierId.GetHashCode() ^ DateTime.UtcNow.Minute);
            var dlrRate = 0.85m + (decimal)(rng.NextDouble() * 0.12);
            var latency = 200 + rng.Next(-50, 150);
            var errorRate = 0.01m + (decimal)(rng.NextDouble() * 0.03);

            var healthScore = CalculateScore(dlrRate, latency, errorRate);

            var record = new CarrierHealthRecord
            {
                CarrierId = carrierId,
                HealthScore = healthScore,
                DeliveryRate = dlrRate,
                AvgLatencyMs = latency,
                ErrorRate = errorRate,
                SampledAt = DateTime.UtcNow
            };
            db.HealthRecords.Add(record);

            var rules = await db.AlertRules
                .Where(r => r.Active && (r.CarrierId == null || r.CarrierId == carrierId))
                .ToListAsync(ct);

            foreach (var rule in rules)
            {
                var metricValue = rule.MetricName switch
                {
                    "health_score"    => (decimal)healthScore,
                    "delivery_rate"   => dlrRate,
                    "avg_latency_ms"  => (decimal)latency,
                    "error_rate"      => errorRate,
                    _ => 0m
                };

                bool triggered = rule.Operator == AlertOperator.GreaterThan
                    ? metricValue > rule.Threshold
                    : metricValue < rule.Threshold;

                var openEvent = await db.AlertEvents
                    .FirstOrDefaultAsync(e => e.RuleId == rule.Id && e.CarrierId == carrierId && e.ResolvedAt == null, ct);

                if (triggered && openEvent is null)
                {
                    db.AlertEvents.Add(new AlertEvent
                    {
                        RuleId = rule.Id,
                        CarrierId = carrierId,
                        MetricValue = metricValue,
                        FiredAt = DateTime.UtcNow
                    });
                    logger.LogWarning("Alert fired: {Rule} for {Carrier} value={Value}", rule.Description, carrierId, metricValue);
                }
                else if (!triggered && openEvent is not null)
                {
                    openEvent.ResolvedAt = DateTime.UtcNow;
                }
            }

            await db.SaveChangesAsync(ct);

            // Push health update via SignalR
            var update = new { carrier_id = carrierId, health_score = healthScore, delivery_rate = dlrRate, avg_latency_ms = latency, sampled_at = DateTime.UtcNow };
            await hub.Clients.Group($"carrier:{carrierId}").SendAsync("HealthUpdate", update, ct);
            await hub.Clients.Group("all").SendAsync("HealthUpdate", update, ct);
        }
    }

    private static int CalculateScore(decimal dlrRate, int latencyMs, decimal errorRate)
    {
        var score = 100;
        if (dlrRate < 0.95m) score -= (int)((0.95m - dlrRate) * 200);
        if (latencyMs > 300) score -= (latencyMs - 300) / 10;
        if (errorRate > 0.02m) score -= (int)((errorRate - 0.02m) * 1000);
        return Math.Clamp(score, 0, 100);
    }
}
