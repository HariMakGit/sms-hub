namespace ShortCodeManager.Models;

public class MoRoute
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public Guid ShortCodeId { get; set; }
    public string TenantId { get; set; } = "";
    public string WebhookUrl { get; set; } = "";
    public bool Active { get; set; } = true;
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;

    public ShortCode? ShortCode { get; set; }
}
