namespace BillingApi.Models;

public class TenantBalance
{
    public string TenantId { get; set; } = "";
    public decimal Balance { get; set; }
    public string Currency { get; set; } = "USD";
    public decimal CreditLimit { get; set; }  // 0 = prepaid only
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;
}
