using System.Security.Claims;
using AuthService.Data;
using AuthService.Models;
using AuthService.Services;
using Microsoft.EntityFrameworkCore;

namespace AuthService.Endpoints;

public static class ApiKeyEndpoints
{
    public static void MapApiKeyEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/api-keys");

        // POST /api/api-keys/validate — no auth; called by other services to validate a key.
        // Registered before the RequireAuthorization group to keep it public.
        g.MapPost("/validate", async (ValidateRequest req, AuthDbContext db, ApiKeyService keyService) =>
        {
            if (string.IsNullOrWhiteSpace(req.Key))
                return Results.Problem("key is required", statusCode: 400);

            var hash = keyService.Hash(req.Key);
            var key = await db.ApiKeys
                .Include(k => k.User)
                .FirstOrDefaultAsync(k =>
                    k.KeyHash == hash &&
                    k.Active &&
                    (k.ExpiresAt == null || k.ExpiresAt > DateTime.UtcNow));

            if (key?.User is null || !key.User.Active)
                return Results.Problem("Invalid or expired API key", statusCode: 401);

            // Update last-used timestamp asynchronously (non-blocking best-effort).
            key.LastUsedAt = DateTime.UtcNow;
            await db.SaveChangesAsync();

            return Results.Ok(new ApiKeyValidationResult(
                key.TenantId,
                key.UserId.ToString(),
                key.Scopes));
        });

        var auth = g.MapGroup("").RequireAuthorization();

        // GET /api/api-keys — list keys (admins see all in tenant; operators see own)
        auth.MapGet("", async (AuthDbContext db, ClaimsPrincipal principal) =>
        {
            var (tenantId, userId, role) = ExtractClaims(principal);
            var q = db.ApiKeys.AsQueryable();
            q = role == "Admin"
                ? q.Where(k => k.TenantId == tenantId)
                : q.Where(k => k.UserId == userId);

            return await q
                .OrderByDescending(k => k.CreatedAt)
                .Select(k => ApiKeyDto.From(k))
                .ToListAsync();
        });

        // POST /api/api-keys — generate new key (raw value returned once only)
        auth.MapPost("", async (CreateApiKeyRequest req, AuthDbContext db, ClaimsPrincipal principal, ApiKeyService keyService) =>
        {
            var (tenantId, userId, _) = ExtractClaims(principal);
            if (string.IsNullOrWhiteSpace(req.Name))
                return Results.Problem("name is required", statusCode: 400);

            var (raw, hash) = keyService.Generate();
            var key = new ApiKey
            {
                UserId = userId,
                TenantId = tenantId,
                Name = req.Name,
                KeyHash = hash,
                Scopes = req.Scopes ?? "sms:send",
                ExpiresAt = req.ExpiresAt,
            };
            db.ApiKeys.Add(key);
            await db.SaveChangesAsync();

            // Return the raw key exactly once — it cannot be retrieved again.
            return Results.Created($"/api/api-keys/{key.Id}",
                new ApiKeyCreatedResponse(ApiKeyDto.From(key), raw));
        });

        // DELETE /api/api-keys/{id} — revoke (admin or owner)
        auth.MapDelete("{id:guid}", async (Guid id, AuthDbContext db, ClaimsPrincipal principal) =>
        {
            var (tenantId, userId, role) = ExtractClaims(principal);
            var key = await db.ApiKeys.FindAsync(id);
            if (key is null || key.TenantId != tenantId) return Results.NotFound();
            if (role != "Admin" && key.UserId != userId) return Results.Forbid();

            key.Active = false;
            await db.SaveChangesAsync();
            return Results.NoContent();
        });
    }

    private static (string TenantId, Guid UserId, string Role) ExtractClaims(ClaimsPrincipal p)
    {
        var tenantId = p.FindFirst("tenant_id")?.Value ?? "";
        var role = p.FindFirst("role")?.Value ?? "";
        Guid.TryParse(p.FindFirst(System.IdentityModel.Tokens.Jwt.JwtRegisteredClaimNames.Sub)?.Value, out var userId);
        return (tenantId, userId, role);
    }
}

public record ApiKeyDto(
    Guid Id, string TenantId, Guid UserId, string Name,
    string Scopes, bool Active, DateTime? ExpiresAt, DateTime? LastUsedAt, DateTime CreatedAt)
{
    public static ApiKeyDto From(ApiKey k) =>
        new(k.Id, k.TenantId, k.UserId, k.Name, k.Scopes, k.Active, k.ExpiresAt, k.LastUsedAt, k.CreatedAt);
}

public record ApiKeyCreatedResponse(ApiKeyDto Key, string RawKey);
public record ApiKeyValidationResult(string TenantId, string UserId, string Scopes);
public record ValidateRequest(string Key);
public record CreateApiKeyRequest(string Name, string? Scopes, DateTime? ExpiresAt);
