namespace PaymentService.Models;

public class AutoTopUpRule
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public string TenantId { get; set; } = "";
    public decimal ThresholdAmount { get; set; }
    public decimal TopUpAmount { get; set; }
    public string Currency { get; set; } = "USD";
    public bool Enabled { get; set; } = true;
    public DateTime? LastTriggeredAt { get; set; }
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;
}
