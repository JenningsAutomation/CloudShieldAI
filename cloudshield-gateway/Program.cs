using Npgsql;

var builder = WebApplication.CreateBuilder(args);

var connectionString = builder.Configuration.GetConnectionString("PostgresDB");
var app = builder.Build();

app.MapGet("/", () => "CloudShield-AI Master Control Plane API");

app.MapGet("/api/dashboard/actions/pending", async () =>
{
    var pendingActions =new List<object>();
    await using var conn=new NpgsqlConnection(connectionString);
    await conn.OpenAsync();

    var sql="SELECT id, document_id, action_type, description, status FROM agent_actions WHERE status='PENDING';";
    await using var cmd=new NpgsqlCommand(sql, conn);
    await using var reader=await cmd.ExecuteReaderAsync();

    while(await reader.ReadAsync())
    {
        pendingActions.Add(new
        {
            Id=reader.GetGuid(0),
            DocumentId = reader.GetGuid(1),
            ActionType = reader.GetString(2),
            Description = reader.GetString(3),
            Status=reader.GetString(4)
        });
    }
    return Results.Ok(pendingActions);
});

app.MapPost("/api/dashboard/actions/{id}/approve",async (Guid id)=>
{
    await using var conn = new NpgsqlConnection(connectionString);
    await conn.OpenAsync();

    var sql = "UPDATE agent_actions SET status = 'APPROVED' WHERE id = @id;";
    await using var cmd = new NpgsqlCommand(sql, conn);
    cmd.Parameters.AddWithValue("id",id);

    int rowsAffected = await cmd.ExecuteNonQueryAsync();

    if (rowsAffected == 0)
    {
        return Results.NotFound(new { Message = $"Action ID {id} not found."});
    }
    Console.WriteLine($"Admin Callback: Security Patch Action {id} state changed to APPROVED.");
    return Results.Ok(new {Message = $"Action {id} authorized. Deploying compliance patch to target cloud group."});
});

app.Run();
