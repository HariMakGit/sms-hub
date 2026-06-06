using System.Security.Claims;
using AuthService.Data;
using AuthService.Models;
using AuthService.Services;
using Microsoft.EntityFrameworkCore;

namespace AuthService.Endpoints;

public static class UserEndpoints
{
    public static void MapUserEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/users").RequireAuthorization();

        // GET /api/users — admins see all tenant users; operators see only themselves
        g.MapGet("", async (AuthDbContext db, ClaimsPrincipal principal) =>
        {
            var (tenantId, userId, role) = ExtractClaims(principal);
            if (role == "Admin")
            {
                var all = await db.Users
                    .Where(u => u.TenantId == tenantId)
                    .OrderBy(u => u.Email)
                    .Select(u => UserDto.From(u))
                    .ToListAsync();
                return Results.Ok(all);
            }
            var self = await db.Users.Where(u => u.Id == userId).Select(u => UserDto.From(u)).ToListAsync();
            return Results.Ok(self);
        });

        // GET /api/users/{id} — admin or self
        g.MapGet("{id:guid}", async (Guid id, AuthDbContext db, ClaimsPrincipal principal) =>
        {
            var (tenantId, userId, role) = ExtractClaims(principal);
            if (role != "Admin" && userId != id)
                return Results.Forbid();

            var user = await db.Users.FindAsync(id);
            if (user is null || user.TenantId != tenantId) return Results.NotFound();
            return Results.Ok(UserDto.From(user));
        });

        // POST /api/users — admin only
        g.MapPost("", async (CreateUserRequest req, AuthDbContext db, ClaimsPrincipal principal, PasswordService passwords) =>
        {
            var (tenantId, _, role) = ExtractClaims(principal);
            if (role != "Admin")
                return Results.Forbid();
            if (string.IsNullOrWhiteSpace(req.Email) || string.IsNullOrWhiteSpace(req.Password))
                return Results.Problem("email and password are required", statusCode: 400);

            var email = req.Email.ToLowerInvariant();
            if (await db.Users.AnyAsync(u => u.Email == email))
                return Results.Problem("email already exists", statusCode: 409);

            var user = new User
            {
                TenantId = tenantId,
                Email = email,
                PasswordHash = passwords.Hash(req.Password),
                Role = req.Role ?? "Operator",
            };
            db.Users.Add(user);
            await db.SaveChangesAsync();
            return Results.Created($"/api/users/{user.Id}", UserDto.From(user));
        });

        // PUT /api/users/{id} — admin or self (self cannot change own role)
        g.MapPut("{id:guid}", async (Guid id, UpdateUserRequest req, AuthDbContext db, ClaimsPrincipal principal) =>
        {
            var (tenantId, userId, role) = ExtractClaims(principal);
            if (role != "Admin" && userId != id)
                return Results.Forbid();

            var user = await db.Users.FindAsync(id);
            if (user is null || user.TenantId != tenantId) return Results.NotFound();

            if (!string.IsNullOrWhiteSpace(req.Email)) user.Email = req.Email.ToLowerInvariant();
            if (req.Active.HasValue) user.Active = req.Active.Value;
            // Only admins can change roles
            if (role == "Admin" && !string.IsNullOrWhiteSpace(req.Role)) user.Role = req.Role;

            await db.SaveChangesAsync();
            return Results.Ok(UserDto.From(user));
        });

        // POST /api/users/{id}/change-password — admin or self
        g.MapPost("{id:guid}/change-password", async (
            Guid id, ChangePasswordRequest req, AuthDbContext db,
            ClaimsPrincipal principal, PasswordService passwords) =>
        {
            var (tenantId, userId, role) = ExtractClaims(principal);
            if (role != "Admin" && userId != id)
                return Results.Forbid();

            var user = await db.Users.FindAsync(id);
            if (user is null || user.TenantId != tenantId) return Results.NotFound();

            if (string.IsNullOrWhiteSpace(req.NewPassword) || req.NewPassword.Length < 8)
                return Results.Problem("new_password must be at least 8 characters", statusCode: 400);

            // Non-admins must provide their current password
            if (role != "Admin")
            {
                if (string.IsNullOrWhiteSpace(req.CurrentPassword) || !passwords.Verify(req.CurrentPassword, user.PasswordHash))
                    return Results.Problem("current_password is incorrect", statusCode: 400);
            }

            user.PasswordHash = passwords.Hash(req.NewPassword);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });

        // DELETE /api/users/{id} — admin only
        g.MapDelete("{id:guid}", async (Guid id, AuthDbContext db, ClaimsPrincipal principal) =>
        {
            var (tenantId, _, role) = ExtractClaims(principal);
            if (role != "Admin") return Results.Forbid();

            var user = await db.Users.FindAsync(id);
            if (user is null || user.TenantId != tenantId) return Results.NotFound();

            db.Users.Remove(user);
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

public record UserDto(Guid Id, string TenantId, string Email, string Role, bool Active, DateTime CreatedAt)
{
    public static UserDto From(User u) => new(u.Id, u.TenantId, u.Email, u.Role, u.Active, u.CreatedAt);
}

public record CreateUserRequest(string Email, string Password, string? Role);
public record UpdateUserRequest(string? Email, string? Role, bool? Active);
public record ChangePasswordRequest(string? CurrentPassword, string NewPassword);
