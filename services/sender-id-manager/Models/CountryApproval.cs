namespace SenderIdManager.Models;

public enum ApprovalStatus { Pending, Approved, Rejected }

public class CountryApproval
{
    public Guid Id { get; set; } = Guid.NewGuid();
    public Guid SenderIdId { get; set; }
    public string CountryCode { get; set; } = "";
    public ApprovalStatus Status { get; set; } = ApprovalStatus.Pending;
    public DateTime SubmittedAt { get; set; } = DateTime.UtcNow;
    public DateTime? ReviewedAt { get; set; }
    public string? Notes { get; set; }

    public SenderId SenderIdEntity { get; set; } = null!;
}
