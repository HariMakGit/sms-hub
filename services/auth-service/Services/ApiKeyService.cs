using System.Security.Cryptography;
using System.Text;

namespace AuthService.Services;

public class ApiKeyService
{
    // Format: smshub_sk_<32-bytes-hex>  — prefix helps operators identify leaked keys
    public (string Raw, string Hash) Generate()
    {
        var raw = "smshub_sk_" + Convert.ToHexString(RandomNumberGenerator.GetBytes(32)).ToLower();
        return (raw, Hash(raw));
    }

    public string Hash(string key)
    {
        var bytes = SHA256.HashData(Encoding.UTF8.GetBytes(key));
        return Convert.ToHexString(bytes).ToLower();
    }
}
