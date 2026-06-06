namespace CampaignService.Models;

public class Campaign
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public string TenantId { get; set; } = "";
    public string Name { get; set; } = "";
    public Guid ListId { get; set; }
    public Guid TemplateId { get; set; }
    public string Status { get; set; } = CampaignStatus.Draft;
    public string SenderID { get; set; } = "";
    public DateTime? ScheduledAt { get; set; }
    public DateTime? StartedAt { get; set; }
    public DateTime? CompletedAt { get; set; }
    public int SentCount { get; set; } = 0;
    public int FailedCount { get; set; } = 0;
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;

    public ContactList? ContactList { get; set; }
    public MessageTemplate? Template { get; set; }
}

public static class CampaignStatus
{
    public const string Draft = "Draft";
    public const string Scheduled = "Scheduled";
    public const string Running = "Running";
    public const string Paused = "Paused";
    public const string Completed = "Completed";
    public const string Failed = "Failed";
}
