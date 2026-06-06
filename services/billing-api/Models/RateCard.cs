namespace BillingApi.Models;

public class RateCard
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public string TenantId { get; set; } = "";          // "" = applies to all tenants
    public string DestinationPrefix { get; set; } = ""; // E.164 digits; "" = wildcard
    public decimal RatePerMessage { get; set; }
    public string Currency { get; set; } = "USD";
    public bool Active { get; set; } = true;
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;
}
