namespace BillingApi.Models;

public class BillingRecord
{
    public string MessageUuid { get; set; } = "";
    public string TenantId { get; set; } = "";
    public string CarrierId { get; set; } = "";
    public string DestinationAddr { get; set; } = "";
    public string Status { get; set; } = "";
    public decimal RatePerMessage { get; set; }
    public string Currency { get; set; } = "USD";
    public long DoneAtMs { get; set; }
    public DateTime BilledAt { get; set; } = DateTime.UtcNow;
}
