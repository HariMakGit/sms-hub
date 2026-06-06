using Microsoft.EntityFrameworkCore;
using SenderIdManager.Data;
using SenderIdManager.Models;

namespace SenderIdManager.Endpoints;

public static class SenderIdEndpoints
{
    // Valid state-machine transitions
    private static readonly Dictionary<SenderIdStatus, HashSet<SenderIdStatus>> AllowedTransitions = new()
    {
        [SenderIdStatus.Pending]   = [SenderIdStatus.Approved, SenderIdStatus.Rejected],
        [SenderIdStatus.Approved]  = [SenderIdStatus.Active,   SenderIdStatus.Rejected],
        [SenderIdStatus.Active]    = [SenderIdStatus.Suspended],
        [SenderIdStatus.Suspended] = [SenderIdStatus.Active],
        [SenderIdStatus.Rejected]  = [],
    };

    public static void MapSenderIdEndpoints(this WebApplication app)
    {
        // ── Sender ID CRUD ───────────────────────────────────────────────────────

        app.MapGet("/api/sender-ids", async (
            SenderIdDbContext db,
            string? tenant_id,
            int page = 1,
            int page_size = 20) =>
        {
            var query = db.SenderIds.AsQueryable();
            if (!string.IsNullOrWhiteSpace(tenant_id))
                query = query.Where(s => s.TenantId == tenant_id);

            var total = await query.CountAsync();
            var items = await query
                .OrderBy(s => s.CreatedAt)
                .Skip((page - 1) * page_size)
                .Take(page_size)
                .Select(s => ToDto(s))
                .ToListAsync();

            return Results.Ok(new { total, page, page_size, items });
        });

        app.MapPost("/api/sender-ids", async (
            SenderIdDbContext db,
            CreateSenderIdRequest req) =>
        {
            if (string.IsNullOrWhiteSpace(req.tenant_id))
                return Results.Problem("tenant_id is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.sender_id))
                return Results.Problem("sender_id is required", statusCode: 400);
            if (req.sender_id.Length > 11)
                return Results.Problem("sender_id must be 11 characters or fewer", statusCode: 400);
            if (!Enum.TryParse<SenderIdType>(req.type, true, out var type))
                return Results.Problem("type must be Shared or Dedicated", statusCode: 400);

            var entity = new SenderId
            {
                TenantId = req.tenant_id,
                SenderId_ = req.sender_id,
                Type = type,
                Description = req.description ?? "",
                Status = SenderIdStatus.Pending,
            };
            db.SenderIds.Add(entity);
            await db.SaveChangesAsync();
            return Results.Created($"/api/sender-ids/{entity.Id}", ToDto(entity));
        });

        app.MapGet("/api/sender-ids/{id:guid}", async (Guid id, SenderIdDbContext db) =>
        {
            var entity = await db.SenderIds.FindAsync(id);
            return entity is null ? Results.NotFound() : Results.Ok(ToDto(entity));
        });

        app.MapPut("/api/sender-ids/{id:guid}/status", async (
            Guid id,
            SenderIdDbContext db,
            UpdateStatusRequest req) =>
        {
            if (!Enum.TryParse<SenderIdStatus>(req.status, true, out var newStatus))
                return Results.Problem("Invalid status value", statusCode: 400);

            var entity = await db.SenderIds.FindAsync(id);
            if (entity is null) return Results.NotFound();

            if (!AllowedTransitions.TryGetValue(entity.Status, out var allowed) ||
                !allowed.Contains(newStatus))
            {
                return Results.Problem(
                    $"Transition from {entity.Status} to {newStatus} is not allowed",
                    statusCode: 400);
            }

            entity.Status = newStatus;
            entity.UpdatedAt = DateTime.UtcNow;
            await db.SaveChangesAsync();
            return Results.Ok(ToDto(entity));
        });

        // ── Country Approvals ────────────────────────────────────────────────────

        app.MapGet("/api/sender-ids/{id:guid}/approvals", async (Guid id, SenderIdDbContext db) =>
        {
            var exists = await db.SenderIds.AnyAsync(s => s.Id == id);
            if (!exists) return Results.NotFound();

            var approvals = await db.CountryApprovals
                .Where(a => a.SenderIdId == id)
                .OrderBy(a => a.SubmittedAt)
                .Select(a => ToApprovalDto(a))
                .ToListAsync();

            return Results.Ok(approvals);
        });

        app.MapPost("/api/sender-ids/{id:guid}/approvals", async (
            Guid id,
            SenderIdDbContext db,
            CreateApprovalRequest req) =>
        {
            if (string.IsNullOrWhiteSpace(req.country_code) || req.country_code.Length != 2)
                return Results.Problem("country_code must be a 2-character ISO code", statusCode: 400);

            var exists = await db.SenderIds.AnyAsync(s => s.Id == id);
            if (!exists) return Results.NotFound();

            var approval = new CountryApproval
            {
                SenderIdId = id,
                CountryCode = req.country_code.ToUpperInvariant(),
                Status = ApprovalStatus.Pending,
                SubmittedAt = DateTime.UtcNow,
            };
            db.CountryApprovals.Add(approval);
            await db.SaveChangesAsync();
            return Results.Created($"/api/sender-ids/{id}/approvals/{approval.Id}", ToApprovalDto(approval));
        });

        app.MapPut("/api/sender-ids/{id:guid}/approvals/{approvalId:guid}", async (
            Guid id,
            Guid approvalId,
            SenderIdDbContext db,
            UpdateApprovalRequest req) =>
        {
            if (!Enum.TryParse<ApprovalStatus>(req.status, true, out var newStatus))
                return Results.Problem("status must be Pending, Approved, or Rejected", statusCode: 400);

            var approval = await db.CountryApprovals
                .FirstOrDefaultAsync(a => a.Id == approvalId && a.SenderIdId == id);
            if (approval is null) return Results.NotFound();

            approval.Status = newStatus;
            approval.Notes = req.notes;
            if (newStatus is ApprovalStatus.Approved or ApprovalStatus.Rejected)
                approval.ReviewedAt = DateTime.UtcNow;

            await db.SaveChangesAsync();
            return Results.Ok(ToApprovalDto(approval));
        });
    }

    private static object ToDto(SenderId s) => new
    {
        id = s.Id,
        tenant_id = s.TenantId,
        sender_id = s.SenderId_,
        type = s.Type.ToString(),
        status = s.Status.ToString(),
        description = s.Description,
        created_at = s.CreatedAt,
        updated_at = s.UpdatedAt,
    };

    private static object ToApprovalDto(CountryApproval a) => new
    {
        id = a.Id,
        sender_id_id = a.SenderIdId,
        country_code = a.CountryCode,
        status = a.Status.ToString(),
        submitted_at = a.SubmittedAt,
        reviewed_at = a.ReviewedAt,
        notes = a.Notes,
    };
}

public record CreateSenderIdRequest(
    string? tenant_id,
    string? sender_id,
    string? type,
    string? description
);

public record UpdateStatusRequest(string status);

public record CreateApprovalRequest(string? country_code);

public record UpdateApprovalRequest(string status, string? notes);
