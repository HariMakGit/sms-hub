namespace ShortCodeManager.Models;

public class Keyword
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public Guid ShortCodeId { get; set; }
    public string Word { get; set; } = "";
    public string Action { get; set; } = "SendResponse"; // Unsubscribe | SendResponse | ForwardWebhook
    public string? ResponseText { get; set; }
    public string? WebhookUrl { get; set; }
    public bool CaseSensitive { get; set; } = false;
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;

    public ShortCode? ShortCode { get; set; }
}
