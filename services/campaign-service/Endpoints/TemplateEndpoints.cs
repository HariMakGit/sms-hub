using CampaignService.Data;
using CampaignService.Models;
using Microsoft.EntityFrameworkCore;

namespace CampaignService.Endpoints;

public static class TemplateEndpoints
{
    public static void MapTemplateEndpoints(this WebApplication app)
    {
        var g = app.MapGroup("/api/templates");

        // GET /api/templates?tenant_id=
        g.MapGet("", async (CampaignDbContext db, string? tenant_id) =>
        {
            var query = db.MessageTemplates.AsQueryable();
            if (!string.IsNullOrEmpty(tenant_id))
                query = query.Where(t => t.TenantId == tenant_id);
            var templates = await query.OrderBy(t => t.Name).ToListAsync();
            return Results.Ok(templates);
        });

        // POST /api/templates
        g.MapPost("", async (CreateTemplateRequest req, CampaignDbContext db) =>
        {
            if (string.IsNullOrWhiteSpace(req.TenantId))
                return Results.Problem("tenant_id is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.Name))
                return Results.Problem("name is required", statusCode: 400);
            if (string.IsNullOrWhiteSpace(req.Body))
                return Results.Problem("body is required", statusCode: 400);

            var template = new MessageTemplate
            {
                TenantId = req.TenantId,
                Name = req.Name,
                Body = req.Body,
            };
            db.MessageTemplates.Add(template);
            await db.SaveChangesAsync();
            return Results.Created($"/api/templates/{template.Id}", template);
        });

        // GET /api/templates/{id}
        g.MapGet("{id:guid}", async (Guid id, CampaignDbContext db) =>
        {
            var template = await db.MessageTemplates.FindAsync(id);
            return template is null ? Results.NotFound() : Results.Ok(template);
        });

        // PUT /api/templates/{id}
        g.MapPut("{id:guid}", async (Guid id, UpdateTemplateRequest req, CampaignDbContext db) =>
        {
            var template = await db.MessageTemplates.FindAsync(id);
            if (template is null) return Results.NotFound();

            if (!string.IsNullOrWhiteSpace(req.Name)) template.Name = req.Name;
            if (!string.IsNullOrWhiteSpace(req.Body)) template.Body = req.Body;
            await db.SaveChangesAsync();
            return Results.Ok(template);
        });

        // DELETE /api/templates/{id}
        g.MapDelete("{id:guid}", async (Guid id, CampaignDbContext db) =>
        {
            var template = await db.MessageTemplates.FindAsync(id);
            if (template is null) return Results.NotFound();
            db.MessageTemplates.Remove(template);
            await db.SaveChangesAsync();
            return Results.NoContent();
        });
    }
}

public record CreateTemplateRequest(string TenantId, string Name, string Body);
public record UpdateTemplateRequest(string? Name, string? Body);
