using AuthService.Data;
using AuthService.Models;
using AuthService.Services;
using Microsoft.EntityFrameworkCore;

namespace AuthService.Endpoints;

public static class AuthEndpoints
{
    public static void MapAuthEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/auth");

        // POST /api/auth/login — email + password → JWT pair
        g.MapPost("/login", async (LoginRequest req, AuthDbContext db, TokenService tokens, PasswordService passwords) =>
        {
            if (string.IsNullOrWhiteSpace(req.Email) || string.IsNullOrWhiteSpace(req.Password))
                return Results.Problem("email and password are required", statusCode: 400);

            var user = await db.Users.FirstOrDefaultAsync(u =>
                u.Email == req.Email.ToLowerInvariant() && u.Active);

            if (user is null || !passwords.Verify(req.Password, user.PasswordHash))
                return Results.Problem("Invalid email or password", statusCode: 401);

            var (refreshRaw, refreshHash) = tokens.CreateRefreshToken();
            db.RefreshTokens.Add(new RefreshToken
            {
                UserId = user.Id,
                TokenHash = refreshHash,
                ExpiresAt = DateTime.UtcNow.Add(TokenService.RefreshTokenTtl),
            });
            await db.SaveChangesAsync();

            return Results.Ok(new TokenResponse(
                tokens.CreateAccessToken(user),
                refreshRaw,
                tokens.AccessTokenTtlSeconds));
        });

        // POST /api/auth/refresh — rotate refresh token, issue new JWT pair
        g.MapPost("/refresh", async (RefreshRequest req, AuthDbContext db, TokenService tokens) =>
        {
            if (string.IsNullOrWhiteSpace(req.RefreshToken))
                return Results.Problem("refresh_token is required", statusCode: 400);

            var hash = tokens.HashString(req.RefreshToken);
            var stored = await db.RefreshTokens
                .Include(t => t.User)
                .FirstOrDefaultAsync(t =>
                    t.TokenHash == hash &&
                    !t.Revoked &&
                    t.ExpiresAt > DateTime.UtcNow);

            if (stored?.User is null || !stored.User.Active)
                return Results.Problem("Invalid or expired refresh token", statusCode: 401);

            // Rotate: revoke old token, issue new pair
            stored.Revoked = true;
            var (newRaw, newHash) = tokens.CreateRefreshToken();
            db.RefreshTokens.Add(new RefreshToken
            {
                UserId = stored.UserId,
                TokenHash = newHash,
                ExpiresAt = DateTime.UtcNow.Add(TokenService.RefreshTokenTtl),
            });
            await db.SaveChangesAsync();

            return Results.Ok(new TokenResponse(
                tokens.CreateAccessToken(stored.User),
                newRaw,
                tokens.AccessTokenTtlSeconds));
        });

        // POST /api/auth/logout — revoke refresh token
        g.MapPost("/logout", async (LogoutRequest req, AuthDbContext db, TokenService tokens) =>
        {
            if (!string.IsNullOrWhiteSpace(req.RefreshToken))
            {
                var hash = tokens.HashString(req.RefreshToken);
                var stored = await db.RefreshTokens.FirstOrDefaultAsync(t => t.TokenHash == hash);
                if (stored is not null)
                {
                    stored.Revoked = true;
                    await db.SaveChangesAsync();
                }
            }
            return Results.NoContent();
        });
    }
}

public record LoginRequest(string Email, string Password);
public record RefreshRequest(string RefreshToken);
public record LogoutRequest(string RefreshToken);
public record TokenResponse(string AccessToken, string RefreshToken, int ExpiresIn, string TokenType = "Bearer");
