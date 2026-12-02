package agenttools

import (
	"webtyp.com/fmt"
	"webtyp.com/model"
)

// schema is the JSON Schema of the tool's flat arguments (D13): read takes words to search; create takes the
// editable fields; update takes which record and the fields to change; delete takes which record.
func (t Tool) schema() *objectSchema {
	s := &objectSchema{}
	switch t.op.Action {
	case model.Read:
		s.props = append(s.props, propertySchema{name: argSearch, kind: "string", description: textWords(textSearch)})
	case model.Delete:
		s.props = append(s.props, propertySchema{name: argWhich, kind: "string", description: textWords(textWhich)})
		s.required = append(s.required, argWhich)
	case model.Update:
		s.props = append(s.props, propertySchema{name: argWhich, kind: "string", description: textWords(textWhich)})
		s.required = append(s.required, argWhich)
		s.props = append(s.props, t.fieldProperties()...)
	case model.Create:
		s.props = append(s.props, t.fieldProperties()...)
		for _, f := range t.def.Fields {
			if agentEditable(f) && f.NotNull && f.Type.Storage() != model.FieldBool {
				s.required = append(s.required, f.Name)
			}
		}
	}
	return s
}

func (t Tool) fieldProperties() []propertySchema {
	var props []propertySchema
	for _, f := range t.def.Fields {
		if !agentEditable(f) {
			continue
		}
		p := propertySchema{name: f.Name, kind: jsonKind(f.Type.Storage()), description: fieldWords(f)}
		if other := referencedTable(f); other != nil {
			p.kind = "string"
			if !fmt.HasSuffix(p.description, ".") {
				p.description += "."
			}
			p.description += " " + textWords(textNameOfOne) + " " + entityWords(other) + "."
		} else if p.kind == "string" {
			p.minLength, p.maxLength = f.Minimum, f.Maximum
			p.pattern = patternOf(f.Permitted)
		}
		props = append(props, p)
	}
	return props
}

func jsonKind(t model.FieldType) string {
	switch t {
	case model.FieldInt:
		return "integer"
	case model.FieldFloat:
		return "number"
	case model.FieldBool:
		return "boolean"
	}
	return "string"
}

// patternOf is the JSON Schema pattern of the characters a field permits; empty when it lists none.
func patternOf(p model.Permitted) string {
	var class fmt.Conv
	if p.Letters {
		class.Write("A-Za-zñÑ")
	}
	if p.Tilde {
		class.Write("áéíóúÁÉÍÓÚüÜ")
	}
	if p.Numbers {
		class.Write("0-9")
	}
	if p.Spaces {
		class.Write(" ")
	}
	for _, r := range p.Extra {
		switch r {
		case '\\', ']', '[', '^', '-':
			class.Write(`\`)
		}
		class.Write(string(r))
	}
	chars := class.String()
	if chars == "" {
		return ""
	}
	return "^[" + chars + "]*$"
}

// objectSchema and propertySchema write the JSON Schema through the json codec, so every text is escaped.
type objectSchema struct {
	props    []propertySchema
	required []string
}

func (s *objectSchema) IsNil() bool { return s == nil }
func (s *objectSchema) EncodeFields(w model.FieldWriter) {
	w.String("type", "object")
	w.Object("properties", propertiesSchema(s.props))
	if len(s.required) > 0 {
		arr := w.Array("required", len(s.required))
		for _, name := range s.required {
			arr.String(name)
		}
		arr.Close()
	}
}

type propertiesSchema []propertySchema

func (p propertiesSchema) IsNil() bool { return false }
func (p propertiesSchema) EncodeFields(w model.FieldWriter) {
	for i := range p {
		w.Object(p[i].name, &p[i])
	}
}

type propertySchema struct {
	name, kind, description, pattern string
	minLength, maxLength             int
}

func (p *propertySchema) IsNil() bool { return p == nil }
func (p *propertySchema) EncodeFields(w model.FieldWriter) {
	w.String("type", p.kind)
	w.String("description", p.description)
	if p.minLength > 0 {
		w.Int("minLength", int64(p.minLength))
	}
	if p.maxLength > 0 {
		w.Int("maxLength", int64(p.maxLength))
	}
	if p.pattern != "" {
		w.String("pattern", p.pattern)
	}
}
