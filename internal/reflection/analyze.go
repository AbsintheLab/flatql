package reflection

import (
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Schema holds every analyzed type and registered operation. Registration runs on
// one goroutine at startup; afterwards the schema is read-only and safe for
// concurrent reads.
type Schema struct {
	Queries   map[string]*Operation
	Mutations map[string]*Operation
	plans     map[reflect.Type]*Plan
	names     map[string]reflect.Type
}

func New() *Schema {
	return &Schema{
		Queries:   map[string]*Operation{},
		Mutations: map[string]*Operation{},
		plans:     map[reflect.Type]*Plan{},
		names:     map[string]reflect.Type{},
	}
}

var (
	textMarshaler   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()
)

var scalarKinds = map[reflect.Kind]Kind{
	reflect.Bool:    KindBool,
	reflect.Int8:    KindByte,
	reflect.Int16:   KindShort,
	reflect.Int32:   KindInt,
	reflect.Int64:   KindLong,
	reflect.Int:     KindLong,
	reflect.Uint8:   KindUByte,
	reflect.Uint16:  KindUShort,
	reflect.Uint32:  KindUInt,
	reflect.Uint64:  KindULong,
	reflect.Uint:    KindULong,
	reflect.Float32: KindFloat,
	reflect.Float64: KindDouble,
	reflect.String:  KindString,
}

// Analyze returns the cached plan of struct type t, analyzing it and every type it
// reaches on first use. On error no plan created by this call is kept.
func (s *Schema) Analyze(t reflect.Type) (*Plan, error) {
	if t == nil {
		return nil, errors.New("cannot analyze a nil type")
	}
	var added []reflect.Type
	p, err := s.table(t, t.String(), &added)
	if err != nil {
		s.drop(added)
		return nil, err
	}
	return p, nil
}

// drop removes the plans created by a failed registration, so it leaves no state.
func (s *Schema) drop(added []reflect.Type) {
	for _, t := range added {
		delete(s.plans, t)
		if s.names[t.Name()] == t {
			delete(s.names, t.Name())
		}
	}
}

func (s *Schema) table(t reflect.Type, path string, added *[]reflect.Type) (*Plan, error) {
	if p, ok := s.plans[t]; ok {
		return p, nil
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%s: %s is not a struct", path, t)
	}
	name := t.Name()
	if name == "" || strings.ContainsRune(name, '[') {
		return nil, fmt.Errorf("%s: struct %s must be a named, non-generic type", path, t)
	}
	if other, ok := s.names[name]; ok {
		return nil, fmt.Errorf("%s: type name %s is used by both %s and %s", path, name, other.PkgPath(), t.PkgPath())
	}

	// Stored before its fields are analyzed, so recursive types find it and stop.
	p := &Plan{Name: name, Go: t}
	s.plans[t] = p
	s.names[name] = t
	*added = append(*added, t)

	return p, s.fields(p, added)
}

func (s *Schema) fields(p *Plan, added *[]reflect.Type) error {
	byName := map[string]string{}
	byID := map[uint16]string{}
	pos := 0

	for i := range p.Go.NumField() {
		sf := p.Go.Field(i)
		tag := sf.Tag.Get("flatql")
		if !sf.IsExported() || tag == "-" {
			continue
		}
		path := p.Name + "." + sf.Name
		if sf.Anonymous {
			return fmt.Errorf("%s: embedded fields are not supported", path)
		}

		name, id, err := parseTag(tag, sf.Name, pos)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		pos++
		if prev, ok := byName[name]; ok {
			return fmt.Errorf("%s: name %q is also used by %s.%s", path, name, p.Name, prev)
		}
		if prev, ok := byID[id]; ok {
			return fmt.Errorf("%s: slot id %d is also used by %s.%s", path, id, p.Name, prev)
		}
		byName[name], byID[id] = sf.Name, sf.Name

		typ, optional, err := s.fieldType(sf.Type, path, added)
		if err != nil {
			return err
		}
		p.Fields = append(p.Fields, Field{Name: name, ID: id, Type: typ, Optional: optional, Index: sf.Index})
	}
	return nil
}

// parseTag reads `flatql:"name,id=N"`; an empty name falls back to lowerCamel and a
// missing id to the field's position among the included fields.
func parseTag(tag, goName string, pos int) (string, uint16, error) {
	name, opts, _ := strings.Cut(tag, ",")
	if name == "" {
		name = lowerCamel(goName)
	}
	if !validName(name) {
		return "", 0, fmt.Errorf("invalid name %q", name)
	}

	id := pos
	if opts != "" {
		for opt := range strings.SplitSeq(opts, ",") {
			key, val, ok := strings.Cut(opt, "=")
			if !ok || key != "id" {
				return "", 0, fmt.Errorf("unknown tag option %q", opt)
			}
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 || n > maxSlotID {
				return "", 0, fmt.Errorf("id must be an integer in 0..%d, got %q", maxSlotID, val)
			}
			id = n
		}
	}
	if id > maxSlotID {
		return "", 0, fmt.Errorf("slot id %d exceeds %d", id, maxSlotID)
	}
	return name, uint16(id), nil
}

// fieldType unwraps one pointer level first, so *time.Time is an optional text
// string rather than a required one.
func (s *Schema) fieldType(t reflect.Type, path string, added *[]reflect.Type) (Type, bool, error) {
	if t.Kind() != reflect.Pointer {
		typ, err := s.valueType(t, path, added)
		return typ, false, err
	}
	if t.Elem().Kind() == reflect.Pointer {
		return Type{}, false, fmt.Errorf("%s: pointer to pointer is not supported", path)
	}
	typ, err := s.valueType(t.Elem(), path, added)
	return typ, true, err
}

func (s *Schema) valueType(t reflect.Type, path string, added *[]reflect.Type) (Type, error) {
	if isText(t) {
		return Type{Kind: KindString, Text: true, Go: t}, nil
	}
	if k, ok := scalarKinds[t.Kind()]; ok {
		return Type{Kind: k, Go: t}, nil
	}

	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		elem, nullable := t.Elem(), false
		if elem.Kind() == reflect.Pointer {
			elem, nullable = elem.Elem(), true
		}
		if k := elem.Kind(); (k == reflect.Slice || k == reflect.Array || k == reflect.Pointer) && !isText(elem) {
			return Type{}, fmt.Errorf("%s: %s: vectors of vectors or pointers to pointers are not supported", path, t)
		}
		et, err := s.valueType(elem, path, added)
		if err != nil {
			return Type{}, err
		}
		fixed := 0
		if t.Kind() == reflect.Array {
			fixed = t.Len()
		}
		return Type{Kind: KindVector, Elem: &et, FixedLen: fixed, Nullable: nullable, Go: t}, nil

	case reflect.Struct:
		p, err := s.table(t, path, added)
		return Type{Kind: KindTable, Table: p, Go: t}, err
	}

	return Type{}, fmt.Errorf("%s: %s (%s) is not supported", path, t, t.Kind())
}

func isText(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return (t.Implements(textMarshaler) || p.Implements(textMarshaler)) &&
		(t.Implements(textUnmarshaler) || p.Implements(textUnmarshaler))
}
