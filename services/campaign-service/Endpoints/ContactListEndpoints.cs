using CampaignService.Data;
using CampaignService.Models;
using Microsoft.EntityFrameworkCore;

namespace CampaignService.Endpoints;

public static class ContactListEndpoints
{
    public static void MapContactListEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/contact-lists");

        // GET /api/contact-lists?tenant_id=
        g.MapGet("", async (CampaignDbContext db, string? tenant_id) =>
        {
            var query = db.ContactLists.AsQueryable();
            if (!string.IsNullOrEmpty(tenant_id))
                query = query.Where(l => l.TenantId == tenant_id);
            var lists = await query.OrderBy(l => l.Name).ToListAsync();
            return Results.Ok(lists);
        });

        // POST /api/contact-lists
        g.MapPost("", async (CreateContactListRequest req, CampaignDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(req.TenantId))
                return Results.Problem("tenant_id is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.Name))
                return Results.Problem("name is required", statusCode: 400);

            var list = new ContactList
            {
                TenantId = req.TenantId,
                Name = req.Name,
                Description = req.Description,
            };
            db.ContactLists.Add(list);
            await db.SaveChangesAsync();
            return Results.Created($"/api/contact-lists/{list.Id}", list);
        });

        // GET /api/contact-lists/{id}
        g.MapGet("{id:guid}", async (Guid id, CampaignDbContext db) =>
        {
            var list = await db.ContactLists.FindAsync(id);
            return list is null ? Results.NotFound() : Results.Ok(list);
        });

        // DELETE /api/contact-lists/{id}
        g.MapDelete("{id:guid}", async (Guid id, CampaignDbContext db) =>
        {
            var list = await db.ContactLists.FindAsync(id);
            if (list is null) return Results.NotFound();
            db.ContactLists.Remove(list);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });

        // GET /api/contact-lists/{id}/contacts?page=1&page_size=100
        g.MapGet("{id:guid}/contacts", async (
            Guid id,
            CampaignDbContext db,
            int page = 1,
            int page_size = 100) =>
        {
            var list = await db.ContactLists.FindAsync(id);
            if (list is null) return Results.NotFound();

            page = Math.Max(1, page);
            page_size = Math.Clamp(page_size, 1, 1000);

            var contacts = await db.Contacts
                .Where(c => c.ListId == id)
                .OrderBy(c => c.CreatedAt)
                .Skip((page - 1) * page_size)
                .Take(page_size)
                .ToListAsync();

            var total = await db.Contacts.CountAsync(c => c.ListId == id);
            return Results.Ok(new { total, page, page_size, contacts });
        });

        // POST /api/contact-lists/{id}/contacts
        g.MapPost("{id:guid}/contacts", async (Guid id, CreateContactRequest req, CampaignDbContext db) =>
        {
            var list = await db.ContactLists.FindAsync(id);
            if (list is null) return Results.NotFound();
            if (string.IsNullOrWhiteSpace(req.Msisdn))
                return Results.Problem("msisdn is required", statusCode: 400);

            var contact = new Contact
            {
                ListId = id,
                Msisdn = req.Msisdn,
                FirstName = req.FirstName,
                LastName = req.LastName,
                CustomFieldsJson = string.IsNullOrEmpty(req.CustomFieldsJson) ? "{}" : req.CustomFieldsJson,
            };
            db.Contacts.Add(contact);
            await db.SaveChangesAsync();
            return Results.Created($"/api/contact-lists/{id}/contacts/{contact.Id}", contact);
        });

        // POST /api/contact-lists/{id}/contacts/import
        g.MapPost("{id:guid}/contacts/import", async (Guid id, List<CreateContactRequest> contacts, CampaignDbContext db) =>
        {
            var list = await db.ContactLists.FindAsync(id);
            if (list is null) return Results.NotFound();
            if (contacts.Count > 10000)
                return Results.Problem("Maximum 10000 contacts per import", statusCode: 400);

            var entities = contacts.Select(req => new Contact
            {
                ListId = id,
                Msisdn = req.Msisdn ?? "",
                FirstName = req.FirstName,
                LastName = req.LastName,
                CustomFieldsJson = string.IsNullOrEmpty(req.CustomFieldsJson) ? "{}" : req.CustomFieldsJson,
            }).ToList();

            db.Contacts.AddRange(entities);
            await db.SaveChangesAsync();
            return Results.Ok(new { imported = entities.Count });
        });

        // DELETE /api/contact-lists/{id}/contacts/{contactId}
        g.MapDelete("{id:guid}/contacts/{contactId:guid}", async (Guid id, Guid contactId, CampaignDbContext db) =>
        {
            var contact = await db.Contacts.FirstOrDefaultAsync(c => c.Id == contactId && c.ListId == id);
            if (contact is null) return Results.NotFound();
            db.Contacts.Remove(contact);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });
    }
}

public record CreateContactListRequest(string TenantId, string Name, string? Description);
public record CreateContactRequest(string? Msisdn, string? FirstName, string? LastName, string? CustomFieldsJson);
