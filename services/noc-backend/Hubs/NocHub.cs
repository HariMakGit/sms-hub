using Microsoft.AspNetCore.SignalR;

namespace NocBackend.Hubs;

public class NocHub : Hub
{
    public async Task JoinGroup(string carrierId) =>
        await Groups.AddToGroupAsync(Context.ConnectionId, $"carrier:{carrierId}");

    public async Task LeaveGroup(string carrierId) =>
        await Groups.RemoveFromGroupAsync(Context.ConnectionId, $"carrier:{carrierId}");
}
