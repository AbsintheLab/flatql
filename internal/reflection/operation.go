package reflection

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Operation is a registered use case: a query, a mutation or a field resolver.
type Operation struct {
	ID           uint16 // slot in the root data table: registration order per root type; 0 for resolvers
	Name         string
	perform      reflect.Value // Perform as a function of its receiver, or the function itself
	receiver     reflect.Value // invalid for a function
	Input        reflect.Type
	InputPlan    *Plan // nil for an unnamed empty struct{} input and for field resolvers
	Data         Type  // for field resolvers, the element type of Data
	DataOptional bool
	DataIndex    []int
	HasFailed    bool
	HasStatus    bool // the output has HTTPStatus() int
	Func         bool // Perform is a plain function returning (T, error), not O

	// Direct calls a TypedFunc without reflection; nil for the other forms.
	Direct func(ctx context.Context, in reflect.Value) (reflect.Value, error)
}

// TypedFunc is a function whose types were known at compile time.
type TypedFunc struct {
	fn     reflect.Value
	direct func(ctx context.Context, in reflect.Value) (reflect.Value, error)
}

func NewTypedFunc[I, T any](fn func(context.Context, I) (T, error)) *TypedFunc {
	return &TypedFunc{fn: reflect.ValueOf(fn), direct: func(ctx context.Context, in reflect.Value) (reflect.Value, error) {
		var arg I
		if in.CanAddr() {
			arg = *in.Addr().Interface().(*I) // unlike in.Interface(), does not allocate
		} else {
			arg = in.Interface().(I)
		}
		data, err := fn(ctx, arg)
		return reflect.ValueOf(&data).Elem(), err
	}}
}

// Call runs the use case. ctx is a value of type context.Context itself, not of the
// concrete context: reflect would then check on every call that it implements the
// interface.
func (op *Operation) Call(ctx, in reflect.Value) []reflect.Value {
	if op.Func {
		return op.perform.Call([]reflect.Value{ctx, in})
	}
	// Calling a bound method allocates; passing the receiver does not.
	return op.perform.Call([]reflect.Value{op.receiver, ctx, in})
}

const (
	performSignature = "Perform(context.Context, I) O"
	funcSignature    = "func(context.Context, I) (T, error)"
)

var (
	contextType = reflect.TypeFor[context.Context]()
	errorType   = reflect.TypeFor[error]()
	statusType  = reflect.TypeFor[interface{ HTTPStatus() int }]()
)

func (s *Schema) AddQuery(name string, useCase any) error {
	return s.addRoot(s.Queries, "query", name, useCase)
}

func (s *Schema) AddMutation(name string, useCase any) error {
	return s.addRoot(s.Mutations, "mutation", name, useCase)
}

func (s *Schema) addRoot(ops map[string]*Operation, kind, name string, useCase any) error {
	if !validName(name) {
		return fmt.Errorf("%s %q: invalid name", kind, name)
	}
	if _, ok := ops[name]; ok {
		return fmt.Errorf("%s %q is already registered", kind, name)
	}
	if len(ops) > maxSlotID {
		return fmt.Errorf("%s %q: no slot left, slot ids end at %d", kind, name, maxSlotID)
	}

	var added []reflect.Type
	op, err := s.root(name, useCase, &added)
	if err != nil {
		s.drop(added)
		return fmt.Errorf("%s %q: %w", kind, name, err)
	}
	op.ID = uint16(len(ops))
	ops[name] = op
	return nil
}

func (s *Schema) root(name string, useCase any, added *[]reflect.Type) (*Operation, error) {
	op, data, err := operation(name, useCase)
	if err != nil {
		return nil, err
	}
	if op.Data, op.DataOptional, err = s.fieldType(data, name+".Data", added); err != nil {
		return nil, err
	}

	in := op.Input
	if in.Kind() != reflect.Struct {
		return nil, fmt.Errorf("input %s must be a struct", in)
	}
	if in.Name() == "" && in.NumField() == 0 {
		return op, nil // struct{}: an operation without arguments
	}
	op.InputPlan, err = s.table(in, in.String(), added)
	return op, err
}

// AddField registers a batched resolver for "Parent.field". The parent type comes from
// the []Parent input, so it does not need to be registered first.
func (s *Schema) AddField(path string, useCase any) error {
	parent, name, ok := strings.Cut(path, ".")
	if !ok || !validName(parent) || !validName(name) {
		return fmt.Errorf("field %q: want \"Type.field\" with valid names", path)
	}

	var added []reflect.Type
	p, f, err := s.resolver(parent, name, useCase, &added)
	if err != nil {
		s.drop(added)
		return fmt.Errorf("field %q: %w", path, err)
	}
	// Appended only after every check passed, so a failure leaves the plan untouched.
	p.Fields = append(p.Fields, f)
	return nil
}

func (s *Schema) resolver(parent, name string, useCase any, added *[]reflect.Type) (*Plan, Field, error) {
	op, data, err := operation(parent+"."+name, useCase)
	if err != nil {
		return nil, Field{}, err
	}
	in := op.Input
	if in.Kind() != reflect.Slice || in.Elem().Kind() != reflect.Struct || in.Elem().Name() != parent {
		return nil, Field{}, fmt.Errorf("input %s must be []%s", in, parent)
	}
	if data.Kind() != reflect.Slice {
		return nil, Field{}, fmt.Errorf("output field Data %s must be a slice with one result per parent", data)
	}

	p, err := s.table(in.Elem(), parent, added)
	if err != nil {
		return nil, Field{}, err
	}
	if op.Data, op.DataOptional, err = s.fieldType(data.Elem(), parent+"."+name, added); err != nil {
		return nil, Field{}, err
	}

	next := 0
	for _, f := range p.Fields {
		if f.Name == name {
			return nil, Field{}, fmt.Errorf("%s already has a field %q", parent, name)
		}
		next = max(next, int(f.ID)+1)
	}
	if next > maxSlotID {
		return nil, Field{}, fmt.Errorf("%s has no slot left: slot ids end at %d", parent, maxSlotID)
	}
	return p, Field{Name: name, ID: uint16(next), Type: op.Data, Optional: op.DataOptional, Resolver: op}, nil
}

// operation checks the Perform signature and the output contract. It returns the
// type of the output's Data field for the caller to analyze.
func operation(name string, useCase any) (*Operation, reflect.Type, error) {
	v := reflect.ValueOf(useCase)
	if !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil()) {
		return nil, nil, errors.New("use case is nil")
	}

	if tf, ok := useCase.(*TypedFunc); ok {
		op, data, err := function(name, tf.fn)
		if err != nil {
			return nil, nil, err
		}
		op.Direct = tf.direct
		return op, data, nil
	}

	// A Perform method wins, even on a named function type (D-17).
	m := v.MethodByName("Perform")
	if !m.IsValid() {
		if _, ok := reflect.PointerTo(v.Type()).MethodByName("Perform"); ok && v.Kind() != reflect.Pointer {
			return nil, nil, fmt.Errorf("%s declares Perform on its pointer receiver: pass a pointer", v.Type())
		}
		if v.Kind() == reflect.Func {
			return function(name, v)
		}
		return nil, nil, fmt.Errorf("%s has no method %s and is not a %s", v.Type(), performSignature, funcSignature)
	}
	mt := m.Type()
	if mt.NumIn() != 2 || mt.In(0) != contextType || mt.NumOut() != 1 || mt.IsVariadic() {
		return nil, nil, fmt.Errorf("%s.Perform is %s, want %s", v.Type(), mt, performSignature)
	}

	out := mt.Out(0)
	if out.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("output %s must be a struct with a Data field", out)
	}
	data, ok := out.FieldByName("Data")
	if !ok {
		return nil, nil, fmt.Errorf("output %s must be a struct with a Data field", out)
	}
	hasFailed, err := failedMethod(out)
	if err != nil {
		return nil, nil, err
	}

	method, _ := v.Type().MethodByName("Perform")
	return &Operation{Name: name, perform: method.Func, receiver: v, Input: mt.In(1), DataIndex: data.Index, HasFailed: hasFailed, HasStatus: out.Implements(statusType)}, data.Type, nil
}

// function checks the plain function form: its second result is the error, its first
// the data, so it has no output struct, Failed method or HTTPStatus.
func function(name string, v reflect.Value) (*Operation, reflect.Type, error) {
	want := fmt.Sprintf("want %s or a value with %s", funcSignature, performSignature)
	if v.IsNil() {
		return nil, nil, fmt.Errorf("function is nil; %s", want)
	}
	t := v.Type()
	if t.NumIn() != 2 || t.In(0) != contextType || t.NumOut() != 2 || t.Out(1) != errorType || t.IsVariadic() {
		return nil, nil, fmt.Errorf("function is %s; %s", t, want)
	}
	// FBS() names the input table after the type, so it needs a name (D-17).
	if in := t.In(1); in.Kind() == reflect.Struct && in.Name() == "" && in.NumField() > 0 {
		return nil, nil, fmt.Errorf("input %s must be a named type; %s", in, want)
	}
	return &Operation{Name: name, perform: v, Input: t.In(1), Func: true}, t.Out(0), nil
}

// failedMethod reports whether out has Failed() error. A missing method is allowed:
// that use case never fails. A wrong one is rejected rather than silently ignored.
func failedMethod(out reflect.Type) (bool, error) {
	m, ok := out.MethodByName("Failed")
	if !ok {
		if _, ok := reflect.PointerTo(out).MethodByName("Failed"); ok {
			return false, fmt.Errorf("%s declares Failed on its pointer receiver; declare it on the value", out)
		}
		return false, nil
	}
	if m.Type.NumIn() != 1 || m.Type.NumOut() != 1 || m.Type.Out(0) != errorType {
		return false, fmt.Errorf("%s.Failed is %s, want func() error", out, m.Type)
	}
	return true, nil
}
