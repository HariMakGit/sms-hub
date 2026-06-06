using ConfigService.Data;
using ConfigService.Models;
using Microsoft.EntityFrameworkCore;

namespace ConfigService.Endpoints;

public static class CarrierEndpoints
{
    public static void MapCarrierEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/carriers");

        g.MapGet("", async (ConfigDbContext db) =>
            await db.Carriers.OrderBy(c => c.Name).ToListAsync());

        g.MapGet("{id:guid}", async (Guid id, ConfigDbContext db) =>
            await db.Carriers.FindAsync(id) is Carrier c
                ? Results.Ok(c)
                : Results.NotFound());

        g.MapPost("", async (CarrierRequest req, ConfigDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(req.Name))
                return Results.Problem("name is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.SmppHost))
                return Results.Problem("smpp_host is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.SystemId))
                return Results.Problem("system_id is required", statusCode: 400);

            var carrier = new Carrier
            {
                Name = req.Name,
                SmppHost = req.SmppHost,
                SmppPort = req.SmppPort ?? 2775,
                SystemId = req.SystemId,
                Password = req.Password ?? "",
                Active = req.Active ?? true,
            };
            db.Carriers.Add(carrier);
            await db.SaveChangesAsync();
            return Results.Created($"/api/carriers/{carrier.Id}", carrier);
        });

        g.MapPut("{id:guid}", async (Guid id, CarrierRequest req, ConfigDbContext db) =>
        {
            var carrier = await db.Carriers.FindAsync(id);
            if (carrier is null) return Results.NotFound();

            if (!string.IsNullOrWhiteSpace(req.Name)) carrier.Name = req.Name;
            if (!string.IsNullOrWhiteSpace(req.SmppHost)) carrier.SmppHost = req.SmppHost;
            if (req.SmppPort.HasValue) carrier.SmppPort = req.SmppPort.Value;
            if (!string.IsNullOrWhiteSpace(req.SystemId)) carrier.SystemId = req.SystemId;
            if (req.Password is not null) carrier.Password = req.Password;
            if (req.Active.HasValue) carrier.Active = req.Active.Value;

            await db.SaveChangesAsync();
            return Results.Ok(carrier);
        });

        g.MapDelete("{id:guid}", async (Guid id, ConfigDbContext db) =>
        {
            var carrier = await db.Carriers.FindAsync(id);
            if (carrier is null) return Results.NotFound();
            db.Carriers.Remove(carrier);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });
    }
}

public record CarrierRequest(
    string? Name,
    string? SmppHost,
    int? SmppPort,
    string? SystemId,
    string? Password,
    bool? Active
);
