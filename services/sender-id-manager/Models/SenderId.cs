namespace SenderIdManager.Models;

public enum SenderIdType { Shared, Dedicated }

public enum SenderIdStatus { Pending, Approved, Rejected, Active, Suspended }

public class SenderId
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public string TenantId { get; set; } = "";
    public string SenderId_ { get; set; } = "";
    public SenderIdType Type { get; set; } = SenderIdType.Shared;
    public SenderIdStatus Status { get; set; } = SenderIdStatus.Pending;
    public string Description { get; set; } = "";
    public DateTime CreatedAt { get; set; } = DateTime.UtcNow;
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;

    public ICollection<CountryApproval> CountryApprovals { get; set; } = [];
}
