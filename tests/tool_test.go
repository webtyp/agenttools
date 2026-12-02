package agenttools_test

import (
	"strings"
	"testing"

	"webtyp.com/agenttools"
	"webtyp.com/json"
	"webtyp.com/model"
	"webtyp.com/router"
)

// searchText is a text kind a person types to find a record, as input.Text is.
type searchText struct{ model.Kind }

func (searchText) SearchableText() {}

var paletteColor = model.Definition{
	Name:  "palette_color",
	Allow: model.Read,
	Rules: model.Rules{Read: model.HaveNoBusinessRule},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, ServerOnly: true},
		{Name: "name", Type: searchText{model.Text()}, Label: "Name", NotNull: true},
	},
}

var specialty = model.Definition{
	Name:            "specialty",
	Allow:           model.AllActions,
	OfferedToAgents: model.AllActions,
	AgentAsksFirst:  model.Delete,
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, ServerOnly: true},
		{Name: "tenant_id", Type: model.Text(), NotNull: true, ServerOnly: true},
		{Name: "prefix", Type: searchText{model.Text()}, Label: "Reference code", Help: "Two letters.", NotNull: true,
			Permitted: model.Permitted{Letters: true, Minimum: 2, Maximum: 2}},
		{Name: "name", Type: searchText{model.Text()}, Label: "Name", NotNull: true,
			Permitted: model.Permitted{Letters: true, Tilde: true, Spaces: true, Extra: []rune{'+'}, Minimum: 1, Maximum: 100}},
		{Name: "tone", Type: model.Text(), Label: "Color", Options: &paletteColor},
		{Name: "position", Type: model.Int()},
		{Name: "is_published", Type: model.Bool(), Label: "Published"},
	},
}

var appModules = []model.ModuleDefinition{
	{Name: "service_catalog", Entities: []model.Definition{specialty}},
	{Name: "palette", Entities: []model.Definition{paletteColor}},
}

func specialtyOp(a model.Action) router.Operation {
	return router.Operation{Module: "service_catalog", Entity: "specialty", Action: a}
}

// call is one operation the fake transport received, with its body as JSON.
type call struct {
	op   string
	body string
}

// fakeCaller is the transport edge: it records each call and answers reads from replies (JSON by entity).
type fakeCaller struct {
	calls   []call
	replies map[string]string
	refuse  error // when set, every call answers it (the server refused)
}

func (c *fakeCaller) Call(op router.Operation, args model.Encodable, into model.Decodable, done func(error)) {
	var body string
	if err := json.Encode(args, &body); err != nil {
		done(err)
		return
	}
	c.calls = append(c.calls, call{op: op.String(), body: body})
	if c.refuse != nil {
		done(c.refuse)
		return
	}
	if into != nil {
		reply, ok := c.replies[op.Entity]
		if !ok {
			reply = "[]"
		}
		if err := json.Decode(reply, into); err != nil {
			done(err)
			return
		}
	}
	done(nil)
}
func (c *fakeCaller) Dispatch(router.Operation, model.Encodable) {}

func run(t *testing.T, tool agenttools.Tool, c *fakeCaller, input string) (string, error) {
	t.Helper()
	var reply string
	var err error
	ran := false
	tool.Run(input, c, func(r string, e error) { reply, err, ran = r, e, true })
	if !ran {
		t.Fatal("Run never answered")
	}
	return reply, err
}

func toolFor(t *testing.T, a model.Action) agenttools.Tool {
	t.Helper()
	tool, err := agenttools.For(specialtyOp(a), &specialty, appModules)
	if err != nil {
		t.Fatalf("For: %v", err)
	}
	return tool
}

func TestFor_SchemaIsFlatFieldsWithRules(t *testing.T) {
	tool := toolFor(t, model.Create)
	s := tool.InputSchema
	for _, want := range []string{`"prefix"`, `"maxLength":2`, `"pattern":"^[A-Za-zñÑ]*$"`, `"tone"`, `palette color`, `"required":["prefix","name"]`} {
		if !strings.Contains(s, want) {
			t.Errorf("schema lacks %s:\n%s", want, s)
		}
	}
	for _, hidden := range []string{`"id"`, `"tenant_id"`, `"records"`} {
		if strings.Contains(s, hidden) {
			t.Errorf("schema must not show %s:\n%s", hidden, s)
		}
	}
	if tool.Name != "service_catalog.specialty.create" || tool.ReadOnly || tool.AsksFirst {
		t.Errorf("unexpected tool %+v", tool)
	}
}

func TestFor_UpdateAndDeleteAskWhich(t *testing.T) {
	up := toolFor(t, model.Update)
	if !strings.Contains(up.InputSchema, `"required":["which"]`) {
		t.Errorf("update must require only which: %s", up.InputSchema)
	}
	del := toolFor(t, model.Delete)
	if !del.AsksFirst || !strings.Contains(del.Description, "Ask the person") {
		t.Errorf("delete must ask first: %+v", del)
	}
	if read := toolFor(t, model.Read); !read.ReadOnly {
		t.Error("read must be read-only")
	}
}

func TestFor_RefusesWhatIsNotOffered(t *testing.T) {
	def := specialty
	def.OfferedToAgents = model.Read
	if _, err := agenttools.For(specialtyOp(model.Update), &def, appModules); err == nil {
		t.Error("an action not offered must be refused")
	}
	if _, err := agenttools.For(specialtyOp(model.Update), &specialty, appModules[:1]); err == nil {
		t.Error("a field whose table no module serves must be refused")
	}
}

func TestRun_UpdateFindsRecordAndColorByName(t *testing.T) {
	c := &fakeCaller{replies: map[string]string{
		"specialty":     `[{"id":"s1","prefix":"PE","name":"Pediatría"}]`,
		"palette_color": `[{"id":"c7","name":"Verde"}]`,
	}}
	reply, err := run(t, toolFor(t, model.Update), c, `{"which":"Pediatría","tone":"verde"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "Pediatría") {
		t.Errorf("reply %q must name the record", reply)
	}
	last := c.calls[len(c.calls)-1]
	if last.op != "service_catalog.specialty.update" || last.body != `{"ids":["s1"],"fields":["tone"],"record":{"tone":"c7"}}` {
		t.Errorf("unexpected update call %+v", last)
	}
}

func TestRun_SeveralMatchesChangeNothing(t *testing.T) {
	c := &fakeCaller{replies: map[string]string{
		"specialty": `[{"id":"s1","prefix":"PE","name":"Pediatría"},{"id":"s2","prefix":"PD","name":"Pediatría dental"}]`,
	}}
	if _, err := run(t, toolFor(t, model.Delete), c, `{"which":"pedia"}`); err == nil || !strings.Contains(err.Error(), "Pediatría dental") {
		t.Fatalf("expected the candidates, got %v", err)
	}
	if len(c.calls) != 1 {
		t.Errorf("only the lookup may run, got %+v", c.calls)
	}
	// An exact name among several is the one the person meant.
	if _, err := run(t, toolFor(t, model.Delete), c, `{"which":"pediatría"}`); err != nil {
		t.Fatal(err)
	}
	if last := c.calls[len(c.calls)-1]; last.body != `{"ids":["s1"]}` {
		t.Errorf("unexpected delete %+v", last)
	}
}

func TestRun_NoMatchChangesNothing(t *testing.T) {
	c := &fakeCaller{}
	if _, err := run(t, toolFor(t, model.Update), c, `{"which":"Kinesiología","name":"Kine"}`); err == nil {
		t.Fatal("expected an error")
	}
	if len(c.calls) != 1 {
		t.Errorf("only the lookup may run, got %+v", c.calls)
	}
}

func TestRun_CreateSendsRecords(t *testing.T) {
	c := &fakeCaller{}
	if _, err := run(t, toolFor(t, model.Create), c, `{"prefix":"KI","name":"Kinesiología","is_published":true}`); err != nil {
		t.Fatal(err)
	}
	if got := c.calls[0].body; got != `{"records":[{"prefix":"KI","name":"Kinesiología","is_published":true}]}` {
		t.Errorf("unexpected create body %s", got)
	}
}

func TestRun_ReadReturnsVisibleFields(t *testing.T) {
	c := &fakeCaller{replies: map[string]string{"specialty": `[{"id":"s1","tenant_id":"t","prefix":"PE","name":"Pediatría"}]`}}
	reply, err := run(t, toolFor(t, model.Read), c, `{"search":"pe"}`)
	if err != nil {
		t.Fatal(err)
	}
	if reply != `[{"prefix":"PE","name":"Pediatría"}]` {
		t.Errorf("unexpected reply %s", reply)
	}
	if c.calls[0].body != `{"search":"pe"}` {
		t.Errorf("unexpected read %+v", c.calls[0])
	}
}

func TestRun_ReadNamesValuesOfAnotherTable(t *testing.T) {
	c := &fakeCaller{replies: map[string]string{
		"specialty":     `[{"id":"s1","name":"Pediatría","tone":"emerald"},{"id":"s2","name":"Dental","tone":"emerald"}]`,
		"palette_color": `[{"id":"emerald","name":"Esmeralda"}]`,
	}}
	reply, err := run(t, toolFor(t, model.Read), c, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if reply != `[{"name":"Pediatría","tone":"Esmeralda"},{"name":"Dental","tone":"Esmeralda"}]` {
		t.Errorf("the agent must read the color by the name it writes, got %s", reply)
	}
	if len(c.calls) != 2 || c.calls[1].body != `{"id":"emerald"}` {
		t.Errorf("each color is read once, by its id: %+v", c.calls)
	}
}

func TestRun_NoPermissionIsSaidPlainly(t *testing.T) {
	c := &fakeCaller{refuse: model.Forbidden("rpc: 403 forbidden")}
	_, err := run(t, toolFor(t, model.Update), c, `{"which":"Pediatría","name":"Pediatría infantil"}`)
	if err == nil {
		t.Fatal("a refused call must answer an error")
	}
	if strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "no permission") || !strings.Contains(err.Error(), "Change") {
		t.Errorf("the agent must read plain words naming what was refused, got %q", err.Error())
	}
}
