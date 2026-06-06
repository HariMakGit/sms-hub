namespace ConfigService.Models;

public class Tenant
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public string Name { get; set; } = "";
    public string Status { get; set; } = "ACTIVE";  // ACTIVE | SUSPENDED
    public int MaxTps { get; set; } = 100;
    public long DailyQuota { get; set; }             // 0 = unlimited
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;
}
