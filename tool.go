package agenttools

import (
	"webtyp.com/fmt"
	"webtyp.com/json"
	"webtyp.com/lang"
	"webtyp.com/llm"
	"webtyp.com/model"
	"webtyp.com/router"
)

// Tool is one operation of an entity as an AI agent sees it: a name, a description in the person's language,
// flat arguments made from the entity's fields, and whether the agent must ask the person first (the embedded
// llm.ToolDef: Name is "<module>.<entity>.<verb>", valid in MCP and WebMCP; AsksFirst is the action being in
// AgentAsksFirst). The MCP server and webtyp.com/webmcp register it; Run turns the flat arguments into the real crud call.
//
//	tool, err := agenttools.For(router.Operation{Module: "service_catalog", Entity: "specialty", Action: model.Update},
//		&servicecatalog.SpecialtyModel, appModules)
type Tool struct {
	llm.ToolDef

	op   router.Operation
	def  *model.Definition
	refs []agentRef // fields whose value the agent gives as the name of a record of another table (D18)
}

// agentRef is a field whose value is the id of a record of another table, found by its name.
type agentRef struct {
	field string
	read  router.Operation // the read of the other table
	def   *model.Definition
}

// The words an agent reads. Written in English; lang translates them for the person's language.
const (
	textFind      = lang.Text("Find")
	textAdd       = lang.Text("Add")
	textChange    = lang.Text("Change")
	textRemove    = lang.Text("Delete")
	textAskFirst  = lang.Text("Ask the person before doing it.")
	textSearch    = lang.Text("Words to look for. Empty lists the first records.")
	textWhich     = lang.Text("The name of the record, as the person said it.")
	textNameOfOne = lang.Text("Use the name of a record of")
)

const (
	errNotOffered   = "the entity does not offer this action to agents; add it to OfferedToAgents or do not open it: "
	errWrongEntity  = "the operation and the definition name different entities: "
	errNoSearchText = "an agent finds a record by its name, but this table has no field to search; give one field a searchable text kind (input.Text): "
	errRefNoModule  = "a field takes its value from a table that no module of the app serves, so an agent cannot look it up by name; add that module to the app: "
)

// Wire names of the arguments that are not fields of the entity.
const (
	argSearch = "search"
	argWhich  = "which"
)

// For builds the tool an agent sees for op on def. appModules are the modules of the app, used to find which
// module serves a table a field takes its values from (Options or Ref). It refuses an action def does not offer to
// agents, and a tool that must find records by name in a table with nothing to search: at startup, never at the call.
func For(op router.Operation, def *model.Definition, appModules []model.ModuleDefinition) (Tool, error) {
	if def == nil || op.Entity != def.Name {
		return Tool{}, fmt.Err(errWrongEntity, op.String())
	}
	if !def.OfferedToAgents.Has(op.Action) {
		return Tool{}, fmt.Err(errNotOffered, op.String())
	}
	t := Tool{
		ToolDef: llm.ToolDef{
			Name:      op.String(),
			ReadOnly:  op.Action == model.Read,
			AsksFirst: def.AgentAsksFirst.Has(op.Action),
		},
		op:  op,
		def: def,
	}
	if (op.Action == model.Update || op.Action == model.Delete) && len(model.TextSearchFields(def.Fields)) == 0 {
		return Tool{}, fmt.Err(errNoSearchText, def.Name)
	}
	if op.Action != model.Delete { // create and update take names; read answers with them (D18)
		for _, f := range def.Fields {
			if !agentEditable(f) {
				continue
			}
			other := referencedTable(f)
			if other == nil {
				continue
			}
			module, ok := moduleServing(other.Name, appModules)
			if !ok {
				return Tool{}, fmt.Err(errRefNoModule, def.Name+"."+f.Name)
			}
			if len(model.TextSearchFields(other.Fields)) == 0 {
				return Tool{}, fmt.Err(errNoSearchText, other.Name)
			}
			t.refs = append(t.refs, agentRef{field: f.Name, read: router.Operation{Module: module, Entity: other.Name, Action: model.Read}, def: other})
		}
	}
	t.Description = describeTool(op.Action, def, t.AsksFirst)
	var out string
	if err := json.Encode(t.schema(), &out); err != nil {
		return Tool{}, err
	}
	t.InputSchema = out
	return t, nil
}

// agentEditable reports whether an agent may give this field a value: the person could type it in the form.
func agentEditable(f model.Field) bool {
	if f.IsPK() || f.ServerOnly || f.Exclude {
		return false
	}
	return f.DB == nil || !f.DB.Revision
}

// referencedTable is the table whose records fill the field, or nil.
func referencedTable(f model.Field) *model.Definition {
	if f.Options != nil {
		return f.Options
	}
	return f.Ref
}

func moduleServing(entity string, appModules []model.ModuleDefinition) (string, bool) {
	for _, m := range appModules {
		for _, e := range m.Entities {
			if e.Name == entity && e.Allow.Has(model.Read) {
				return m.Name, true
			}
		}
	}
	return "", false
}

// entityWords is how a person says the entity: its name with spaces, translated when the dictionary has it.
func entityWords(def *model.Definition) string {
	return lang.Translate(fmt.Convert(def.Name).Replace("_", " ").String()).String()
}

func describeTool(action model.Action, def *model.Definition, asksFirst bool) string {
	text := actionWords(action, def) + "."
	if asksFirst {
		text += " " + textWords(textAskFirst)
	}
	return text
}

// actionWords is what the tool does in the person's language: «Change specialty».
func actionWords(action model.Action, def *model.Definition) string {
	var verb lang.Text
	switch action {
	case model.Create:
		verb = textAdd
	case model.Read:
		verb = textFind
	case model.Update:
		verb = textChange
	default:
		verb = textRemove
	}
	return textWords(verb) + " " + entityWords(def)
}

// fieldWords is the description of one argument: its help, else its label, else its name.
func fieldWords(f model.Field) string {
	switch {
	case f.Help != "":
		return lang.Translate(f.Help).String()
	case f.Label != "":
		return lang.Translate(f.Label).String()
	}
	return fmt.Convert(f.Name).Replace("_", " ").String()
}

func textWords(t lang.Text) string { return lang.Translate(t).String() }
