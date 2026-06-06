using System.Text.Json;
using CampaignService.Models;

namespace CampaignService.Services;

public static class TemplateRenderer
{
    public static string Render(string template, Contact contact)
    {
        // Replace {{first_name}}, {{last_name}}, {{msisdn}}
        // Parse contact.CustomFieldsJson and replace {{key}} for each key
        var result = template
            .Replace("{{first_name}}", contact.FirstName ?? "")
            .Replace("{{last_name}}", contact.LastName ?? "")
            .Replace("{{msisdn}}", contact.Msisdn);

        if (!string.IsNullOrEmpty(contact.CustomFieldsJson))
        {
            var fields = JsonSerializer.Deserialize<Dictionary<string, string>>(contact.CustomFieldsJson);
            if (fields != null)
                foreach (var (k, v) in fields)
                    result = result.Replace($"{{{{{k}}}}}", v);
        }

        return result;
    }
}
