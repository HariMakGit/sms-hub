namespace CampaignService.Models;

public class Contact
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public Guid ListId { get; set; }
    public string Msisdn { get; set; } = "";
    public string? FirstName { get; set; }
    public string? LastName { get; set; }
    public string CustomFieldsJson { get; set; } = "{}";
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;

    public ContactList? ContactList { get; set; }
}
