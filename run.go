package agenttools

import (
	"webtyp.com/crud"
	"webtyp.com/fmt"
	"webtyp.com/json"
	"webtyp.com/lang"
	"webtyp.com/model"
	"webtyp.com/router"
)

const (
	errWhichMissing    = "say which record to use: put its name in which"
	errNothingToChange = "say what to change: give at least one field besides which"
	errNoMatch         = "no record has this name; check how it is written: "
	errSeveralMatch    = "several records have this name; say which one: "
	errToolNotBuilt    = "this tool was not built with agenttools.For, so it does not know its entity"
	errNoPermission    = "the person signed in has no permission for this, so nothing was changed; an administrator can grant it in Roles:"
)

const (
	textDone = lang.Text("Done:")
)

// whichLimit is how many records a name lookup reads: enough to list the candidates when several match.
const whichLimit = 10

// Run calls the tool with the agent's flat arguments (a JSON object) through caller, so the call carries the
// permissions of whoever is signed in on caller. Names the agent gives (which, or a value of another table) are
// looked up first: one record is used; none or several stop the call and say so, changing nothing (D17, D18).
// done receives the reply for the agent: the records found, or one line saying what was done.
//
//	tool.Run(`{"which":"Pediatría","tone":"verde"}`, caller, func(reply string, err error) { … })
func (t Tool) Run(input string, caller router.Caller, done func(reply string, err error)) {
	done = t.sayNoPermissionPlainly(done)
	if t.def == nil {
		done("", fmt.Err(errToolNotBuilt))
		return
	}
	in := &agentInput{record: newAgentRecord(t.def)}
	if input != "" {
		if err := json.Decode(input, in); err != nil {
			done("", err)
			return
		}
	}
	switch t.op.Action {
	case model.Read:
		t.find(in.search, caller, done)
	case model.Create:
		t.resolveRefs(in.record, 0, caller, func(err error) {
			if err != nil {
				done("", err)
				return
			}
			args := &crud.CreateArgs{Records: []model.Model{in.record}}
			caller.Call(t.op, args, nil, func(err error) { t.reply(in.record.label(), err, done) })
		})
	case model.Update, model.Delete:
		if in.which == "" {
			done("", fmt.Err(errWhichMissing))
			return
		}
		fields := in.record.presentFields()
		if t.op.Action == model.Update && len(fields) == 0 {
			done("", fmt.Err(errNothingToChange))
			return
		}
		lookUp(t.op.Module, t.def, in.which, caller, func(id, label string, err error) {
			if err != nil {
				done("", err)
				return
			}
			if t.op.Action == model.Delete {
				caller.Call(t.op, &crud.DeleteArgs{IDs: []string{id}}, nil, func(err error) { t.reply(label, err, done) })
				return
			}
			t.resolveRefs(in.record, 0, caller, func(err error) {
				if err != nil {
					done("", err)
					return
				}
				args := &crud.UpdateArgs{IDs: []string{id}, Fields: fields, Record: in.record}
				caller.Call(t.op, args, nil, func(err error) { t.reply(label, err, done) })
			})
		})
	}
}

// sayNoPermissionPlainly turns a refusal for lack of permission (model.ErrorForbidden, whatever the transport) into
// words the agent can repeat to the person, naming what was refused.
func (t Tool) sayNoPermissionPlainly(done func(string, error)) func(string, error) {
	return func(reply string, err error) {
		if err != nil && model.KindOf(err) == model.ErrorForbidden && t.def != nil {
			err = fmt.Err(errNoPermission, actionWords(t.op.Action, t.def))
		}
		done(reply, err)
	}
}

func (t Tool) reply(label string, err error, done func(string, error)) {
	if err != nil {
		done("", err)
		return
	}
	done(textWords(textDone)+" "+label, nil)
}

// find answers a read: the records whose text matches words, as a JSON array of the fields an agent can see, with
// each value of another table by its name, as the agent writes it (D18).
func (t Tool) find(words string, caller router.Caller, done func(string, error)) {
	list := &agentRecordList{def: t.def}
	caller.Call(t.op, &crud.ReadArgs{Search: words}, list, func(err error) {
		if err != nil {
			done("", err)
			return
		}
		var pending []refValue
		for _, ref := range t.refs {
			for _, row := range list.rows {
				if v := row.value(ref.field); v != nil && v.present && v.text != "" {
					pending = append(pending, refValue{ref: ref, value: v})
				}
			}
		}
		nameRefs(pending, nil, caller, func(err error) {
			if err != nil {
				done("", err)
				return
			}
			var out string
			if err := json.Encode(list, &out); err != nil {
				done("", err)
				return
			}
			done(out, nil)
		})
	})
}

// refValue is a value read from a field that holds the id of a record of another table.
type refValue struct {
	ref   agentRef
	value *agentValue
}

// namedRecord is a record of another table already read: its id and how a person names it.
type namedRecord struct {
	entity, id, label string
}

// nameRefs replaces each id in pending with the name of its record, reading each record once. A record no longer
// there keeps its id: the agent sees exactly what is stored.
func nameRefs(pending []refValue, known []namedRecord, caller router.Caller, done func(error)) {
	for len(pending) > 0 {
		p := pending[0]
		pending = pending[1:]
		if label, ok := knownLabel(known, p.ref.def.Name, p.value.text); ok {
			p.value.text = label
			continue
		}
		id := p.value.text
		list := &agentRecordList{def: p.ref.def}
		caller.Call(p.ref.read, &crud.ReadArgs{ID: id}, list, func(err error) {
			if err != nil {
				done(err)
				return
			}
			label := id
			if len(list.rows) == 1 && list.rows[0].label() != "" {
				label = list.rows[0].label()
			}
			p.value.text = label
			nameRefs(pending, append(known, namedRecord{entity: p.ref.def.Name, id: id, label: label}), caller, done)
		})
		return
	}
	done(nil)
}

func knownLabel(known []namedRecord, entity, id string) (string, bool) {
	for _, k := range known {
		if k.entity == entity && k.id == id {
			return k.label, true
		}
	}
	return "", false
}

// resolveRefs replaces, from the i-th reference on, each name the agent gave for another table with that record's id.
func (t Tool) resolveRefs(rec *agentRecord, i int, caller router.Caller, done func(error)) {
	for ; i < len(t.refs); i++ {
		ref := t.refs[i]
		v := rec.value(ref.field)
		if v == nil || !v.present {
			continue
		}
		next := i + 1
		lookUp(ref.read.Module, ref.def, v.text, caller, func(id, _ string, err error) {
			if err != nil {
				done(err)
				return
			}
			v.text = id
			t.resolveRefs(rec, next, caller, done)
		})
		return
	}
	done(nil)
}

// lookUp finds the one record of def in module whose name is name: a single match, or the one whose label is exactly
// name among several (a searchable field equal to name). Otherwise it changes nothing and says why.
func lookUp(module string, def *model.Definition, name string, caller router.Caller, done func(id, label string, err error)) {
	list := &agentRecordList{def: def}
	read := router.Operation{Module: module, Entity: def.Name, Action: model.Read}
	caller.Call(read, &crud.ReadArgs{Search: name, Limit: whichLimit}, list, func(err error) {
		if err != nil {
			done("", "", err)
			return
		}
		switch len(list.rows) {
		case 0:
			done("", "", fmt.Err(errNoMatch, name))
			return
		case 1:
			done(list.rows[0].id(), list.rows[0].label(), nil)
			return
		}
		var labels []string
		for _, r := range list.rows {
			if r.isNamed(name) {
				done(r.id(), r.label(), nil)
				return
			}
			labels = append(labels, r.label())
		}
		done("", "", fmt.Err(errSeveralMatch, fmt.JoinSlice(labels, ", ")))
	})
}

// agentInput is the agent's flat arguments: search, which, and the entity's editable fields.
type agentInput struct {
	search, which string
	record        *agentRecord
}

func (a *agentInput) IsNil() bool { return a == nil }
func (a *agentInput) DecodeFields(r model.FieldReader) {
	a.search, _ = r.String(argSearch)
	a.which, _ = r.String(argWhich)
	a.record.DecodeFields(r)
}

// agentRecord is one record of a Definition known only at run time, holding the fields an agent can see. It only
// travels as JSON (to crud and back); it has no Go fields, so Pointers is empty.
type agentRecord struct {
	def    *model.Definition
	values []agentValue // one per def.Fields
}

// agentValue is one field: text holds a JSON string already decoded, or any other JSON value verbatim.
type agentValue struct {
	present, isText bool
	text            string
}

func newAgentRecord(def *model.Definition) *agentRecord {
	return &agentRecord{def: def, values: make([]agentValue, len(def.Fields))}
}

func (r *agentRecord) ModelName() string     { return r.def.Name }
func (r *agentRecord) Schema() []model.Field { return r.def.Fields }
func (r *agentRecord) Pointers() []any       { return nil }
func (r *agentRecord) IsNil() bool           { return r == nil }
func (r *agentRecord) value(name string) *agentValue {
	for i, f := range r.def.Fields {
		if f.Name == name {
			return &r.values[i]
		}
	}
	return nil
}

// EncodeFields writes the fields an agent can see that hold a value.
func (r *agentRecord) EncodeFields(w model.FieldWriter) {
	for i, f := range r.def.Fields {
		v := r.values[i]
		if !v.present || !agentEditable(f) {
			continue
		}
		if v.isText {
			w.String(f.Name, v.text)
		} else {
			w.Raw(f.Name, v.text)
		}
	}
}

// DecodeFields reads every field present: text as text, any other value verbatim for crud to check.
func (r *agentRecord) DecodeFields(rd model.FieldReader) {
	for i, f := range r.def.Fields {
		v := &r.values[i]
		if f.Type.Storage() == model.FieldText {
			v.text, v.present = rd.String(f.Name)
			v.isText = true
		} else {
			v.text, v.present = rd.Raw(f.Name)
		}
	}
}

func (r *agentRecord) presentFields() []string {
	var names []string
	for i, f := range r.def.Fields {
		if r.values[i].present && agentEditable(f) {
			names = append(names, f.Name)
		}
	}
	return names
}

func (r *agentRecord) id() string {
	for i, f := range r.def.Fields {
		if f.IsPK() {
			return r.values[i].text
		}
	}
	return ""
}

// label is how a person names the record: the field marked ItemLabel, else its searchable fields joined.
func (r *agentRecord) label() string {
	for i, f := range r.def.Fields {
		if f.Item == model.ItemLabel {
			return r.values[i].text
		}
	}
	var parts []string
	for _, i := range model.TextSearchFields(r.def.Fields) {
		if r.values[i].text != "" {
			parts = append(parts, r.values[i].text)
		}
	}
	return fmt.JoinSlice(parts, " · ")
}

// isNamed reports whether one of the record's searchable fields is exactly name, ignoring case.
func (r *agentRecord) isNamed(name string) bool {
	wanted := fmt.Convert(name).ToLower().String()
	for _, i := range model.TextSearchFields(r.def.Fields) {
		if fmt.Convert(r.values[i].text).ToLower().String() == wanted {
			return true
		}
	}
	return false
}

// agentRecordList is a read reply of a Definition known only at run time.
type agentRecordList struct {
	def  *model.Definition
	rows []*agentRecord
}

func (l *agentRecordList) Len() int                       { return len(l.rows) }
func (l *agentRecordList) At(i int) model.Fielder         { return l.rows[i] }
func (l *agentRecordList) IsNil() bool                    { return l == nil }
func (l *agentRecordList) EncodeFields(model.FieldWriter) {}
func (l *agentRecordList) DecodeFields(model.FieldReader) {}
func (l *agentRecordList) Append() model.Fielder {
	r := newAgentRecord(l.def)
	l.rows = append(l.rows, r)
	return r
}
