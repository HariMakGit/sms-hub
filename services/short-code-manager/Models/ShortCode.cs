namespace ShortCodeManager.Models;

public class ShortCode
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public string TenantId { get; set; } = "";
    public string Code { get; set; } = "";
    public string CountryCode { get; set; } = "";
    public string Type { get; set; } = "Shared";       // Shared | Dedicated
    public string Status { get; set; } = "Pending";    // Active | Inactive | Pending
    public string? Description { get; set; }
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;

    public ICollection<Keyword> Keywords { get; set; } = [];
    public ICollection<MoRoute> MoRoutes { get; set; } = [];
}
