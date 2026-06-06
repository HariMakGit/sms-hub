namespace ConfigService.Models;

public class Route
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public Guid CarrierId { get; set; }
    public string DestinationPrefix { get; set; } = "";  // E.164 digits, "" = wildcard
    public string TenantId { get; set; } = "";           // "" = all tenants
    public string Strategy { get; set; } = "LCR";        // LCR | WATERFALL
    public decimal CostPerMessage { get; set; }
    public string Currency { get; set; } = "USD";
    public int Priority { get; set; } = 100;             // lower = higher priority
    public int TpsLimit { get; set; }                    // 0 = unlimited
    public long DailyLimit { get; set; }                 // 0 = unlimited
    public bool Active { get; set; } = true;
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;

    public Carrier? Carrier { get; set; }
}
