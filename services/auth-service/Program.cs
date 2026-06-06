using System.Text;
using System.Text.Json;
using AuthService.Data;
using AuthService.Endpoints;
using AuthService.Models;
using AuthService.Services;
using Microsoft.AspNetCore.Authentication.JwtBearer;
using Microsoft.EntityFrameworkCore;
using Microsoft.IdentityModel.Tokens;

var builder = WebApplication.CreateBuilder(args);
builder.Configuration.AddEnvironmentVariables();

var connStr = Environment.GetEnvironmentVariable("DB_DSN")
    ?? builder.Configuration.GetConnectionString("DefaultConnection")
    ?? throw new InvalidOperationException("DB_DSN environment variable or DefaultConnection is required");

builder.Services.AddDbContext<AuthDbContext>(opt => opt.UseNpgsql(connStr));
builder.Services.AddSingleton<PasswordService>();
builder.Services.AddSingleton<ApiKeyService>();
builder.Services.AddSingleton<TokenService>();

// JWT bearer validation — uses the same secret that TokenService signs with.
builder.Services.AddAuthentication(JwtBearerDefaults.AuthenticationScheme)
    .AddJwtBearer(opt =>
    {
        var secret = Environment.GetEnvironmentVariable("JWT_SECRET")
            ?? throw new InvalidOperationException("JWT_SECRET environment variable is required");

        opt.TokenValidationParameters = new TokenValidationParameters
        {
            ValidateIssuer = true,
            ValidIssuer = TokenService.Issuer,
            ValidateAudience = true,
            ValidAudience = TokenService.Audience,
            ValidateLifetime = true,
            ValidateIssuerSigningKey = true,
            IssuerSigningKey = new SymmetricSecurityKey(Encoding.UTF8.GetBytes(secret)),
            ClockSkew = TimeSpan.FromSeconds(30),
        };
    });
builder.Services.AddAuthorization();

builder.Services.ConfigureHttpJsonOptions(opt =>
{
    opt.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower;
    opt.SerializerOptions.ReferenceHandler =
        System.Text.Json.Serialization.ReferenceHandler.IgnoreCycles;
});

var app = builder.Build();

await WaitForDatabaseAsync(app);
await SeedAdminUserAsync(app);

app.UseAuthentication();
app.UseAuthorization();

app.MapGet("/health", () => Results.Ok());
app.MapAuthEndpoints();
app.MapUserEndpoints();
app.MapApiKeyEndpoints();

app.Run();

// ── helpers ───────────────────────────────────────────────────────────────────

static async Task WaitForDatabaseAsync(WebApplication app)
{
    const int maxAttempts = 30;
    using var scope = app.Services.CreateScope();
    var db = scope.ServiceProvider.GetRequiredService<AuthDbContext>();

    for (int i = 1; i <= maxAttempts; i++)
    {
        try
        {
            await db.Database.OpenConnectionAsync();
            db.Database.CloseConnection();
            app.Logger.LogInformation("PostgreSQL ready");
            break;
        }
        catch (Exception ex)
        {
            if (i == maxAttempts) { app.Logger.LogError("Could not connect to PostgreSQL after {Max} attempts", maxAttempts); Environment.Exit(1); }
            app.Logger.LogWarning("PostgreSQL not ready (attempt {Attempt}/{Max}): {Error}", i, maxAttempts, ex.Message);
            await Task.Delay(3000);
        }
    }

    // EnsureCreatedAsync is a no-op when smshub_dev already exists (created by core services).
    // Create tables explicitly so this is idempotent on every restart.
    using var scope2 = app.Services.CreateScope();
    var db2 = scope2.ServiceProvider.GetRequiredService<AuthDbContext>();
    await db2.Database.ExecuteSqlRawAsync("""
        CREATE TABLE IF NOT EXISTS auth_users (
            "Id"           uuid         NOT NULL DEFAULT gen_random_uuid(),
            "TenantId"     varchar(64)  NOT NULL,
            "Email"        varchar(256) NOT NULL,
            "PasswordHash" text         NOT NULL,
            "Role"         varchar(20)  NOT NULL DEFAULT 'Operator',
            "Active"       boolean      NOT NULL DEFAULT true,
            "CreatedAt"    timestamptz  NOT NULL DEFAULT now(),
            "UpdatedAt"    timestamptz  NOT NULL DEFAULT now(),
            CONSTRAINT "PK_auth_users" PRIMARY KEY ("Id")
        );
        CREATE UNIQUE INDEX IF NOT EXISTS "IX_auth_users_Email"    ON auth_users ("Email");
        CREATE        INDEX IF NOT EXISTS "IX_auth_users_TenantId" ON auth_users ("TenantId");

        CREATE TABLE IF NOT EXISTS auth_api_keys (
            "Id"          uuid         NOT NULL DEFAULT gen_random_uuid(),
            "UserId"      uuid         NOT NULL,
            "TenantId"    varchar(64)  NOT NULL,
            "Name"        varchar(100) NOT NULL,
            "KeyHash"     varchar(64)  NOT NULL,
            "Scopes"      varchar(512) NOT NULL DEFAULT '',
            "Active"      boolean      NOT NULL DEFAULT true,
            "ExpiresAt"   timestamptz,
            "LastUsedAt"  timestamptz,
            "CreatedAt"   timestamptz  NOT NULL DEFAULT now(),
            CONSTRAINT "PK_auth_api_keys" PRIMARY KEY ("Id"),
            CONSTRAINT "FK_auth_api_keys_users" FOREIGN KEY ("UserId") REFERENCES auth_users ("Id") ON DELETE CASCADE
        );
        CREATE UNIQUE INDEX IF NOT EXISTS "IX_auth_api_keys_KeyHash"  ON auth_api_keys ("KeyHash");
        CREATE        INDEX IF NOT EXISTS "IX_auth_api_keys_TenantId" ON auth_api_keys ("TenantId");

        CREATE TABLE IF NOT EXISTS auth_refresh_tokens (
            "Id"        uuid        NOT NULL DEFAULT gen_random_uuid(),
            "UserId"    uuid        NOT NULL,
            "TokenHash" varchar(64) NOT NULL,
            "Revoked"   boolean     NOT NULL DEFAULT false,
            "ExpiresAt" timestamptz NOT NULL,
            "CreatedAt" timestamptz NOT NULL DEFAULT now(),
            CONSTRAINT "PK_auth_refresh_tokens" PRIMARY KEY ("Id"),
            CONSTRAINT "FK_auth_refresh_tokens_users" FOREIGN KEY ("UserId") REFERENCES auth_users ("Id") ON DELETE CASCADE
        );
        CREATE UNIQUE INDEX IF NOT EXISTS "IX_auth_refresh_tokens_TokenHash" ON auth_refresh_tokens ("TokenHash");
        CREATE        INDEX IF NOT EXISTS "IX_auth_refresh_tokens_ExpiresAt"  ON auth_refresh_tokens ("ExpiresAt");
        """);
    app.Logger.LogInformation("Auth schema ready");
}

// Seeds the initial admin user from env vars on first run.
// Set SEED_ADMIN_EMAIL + SEED_ADMIN_PASSWORD before first deployment; change password afterwards.
static async Task SeedAdminUserAsync(WebApplication app)
{
    var email = (Environment.GetEnvironmentVariable("SEED_ADMIN_EMAIL") ?? "admin@smshub.local")
                .ToLowerInvariant();
    var password = Environment.GetEnvironmentVariable("SEED_ADMIN_PASSWORD") ?? "ChangeMe123!";
    var tenantId = Environment.GetEnvironmentVariable("SEED_TENANT_ID") ?? "tenant-001";

    using var scope = app.Services.CreateScope();
    var db = scope.ServiceProvider.GetRequiredService<AuthDbContext>();
    var passwords = scope.ServiceProvider.GetRequiredService<PasswordService>();

    if (!await db.Users.AnyAsync(u => u.Email == email))
    {
        db.Users.Add(new User
        {
            TenantId = tenantId,
            Email = email,
            PasswordHash = passwords.Hash(password),
            Role = "Admin",
        });
        await db.SaveChangesAsync();
        app.Logger.LogInformation("Seeded admin user {Email} for tenant {Tenant}", email, tenantId);
    }
}
