namespace AuthService.Models;

public class ApiKey
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public Guid UserId { get; set; }
    public string TenantId { get; set; } = "";   // denormalised for fast lookup
    public string Name { get; set; } = "";
    public string KeyHash { get; set; } = "";     // SHA-256 of the raw key
    public string Scopes { get; set; } = "";      // space-separated: "sms:send sms:read"
    public bool Active { get; set; } = true;
    public DateTime? ExpiresAt { get; set; }
    public DateTime? LastUsedAt { get; set; }
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;

    public User? User { get; set; }
}
