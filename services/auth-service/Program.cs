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
            await db.Database.EnsureCreatedAsync();
            app.Logger.LogInformation("PostgreSQL ready");
            return;
        }
        catch (Exception ex)
        {
            app.Logger.LogWarning("PostgreSQL not ready (attempt {Attempt}/{Max}): {Error}", i, maxAttempts, ex.Message);
            await Task.Delay(3000);
        }
    }
    app.Logger.LogError("Could not connect to PostgreSQL after {Max} attempts", maxAttempts);
    Environment.Exit(1);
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
