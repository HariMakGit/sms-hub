namespace MnpService.Models;

public class MnpRecord
{
    public string Msisdn { get; set; } = "";
    public string Mcc { get; set; } = "";
    public string Mnc { get; set; } = "";
    public string NetworkName { get; set; } = "";
    public string CountryCode { get; set; } = "";
    public DateTime? PortedAt { get; set; }
    public string Source { get; set; } = "";
    public DateTime UpdatedAt { get; set; } = DateTime.UtcNow;
}
