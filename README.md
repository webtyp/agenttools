# agenttools
<img src="docs/img/badges.svg">

An entity seen by an AI agent: the tool's name, a description in the person's language, flat arguments made from the
entity's fields, and the run that turns them into the real crud call. It knows no protocol: the MCP server
(`webtyp.com/mcp`, wired by `appkit`) and the browser (`webtyp.com/webmcp`) announce the same tool.

## What an agent may do

The module offers, the app opens:

```go
var SpecialtyModel = model.Definition{Name: "specialty", Allow: model.AllActions,
	OfferedToAgents: model.AllActions, // what is worth offering to an agent
	AgentAsksFirst:  model.Delete,     // what the agent confirms with the person first
	Fields: …}
```

`definitioncheck` refuses an offer outside `Allow`, an MFA action, or an offered `Delete` that does not ask first.

## Build and run a tool

```go
op := router.Operation{Module: "service_catalog", Entity: "specialty", Action: model.Update}
tool, err := agenttools.For(op, &servicecatalog.SpecialtyModel, appModules) // fails at startup, never at the call
// tool.ToolDef (llm.ToolDef): Name, Description, InputSchema, ReadOnly, AsksFirst — what an agent reads

tool.Run(`{"which":"Pediatría","tone":"verde"}`, caller, func(reply string, err error) { … })
```

The agent sees flat arguments, never the operation's shape:

| Action | Arguments | Call |
|---|---|---|
| read | `search` | `crud.ReadArgs{Search}` → the records, only the fields an agent can see |
| create | the editable fields | `crud.CreateArgs{Records}` |
| update | `which` + the fields to change | `crud.UpdateArgs{IDs, Fields, Record}` |
| delete | `which` | `crud.DeleteArgs{IDs}` |

Names, not ids: `which` and a value from another table (`Options`, `Ref`) are looked up with the table's text search. One
match is used; none or several change nothing and answer why (with the candidates); an exact name among several is used.
The call runs through the `router.Caller` it is given, so it carries the permissions of whoever is signed in there.

[Tests](docs/TESTS.md)
