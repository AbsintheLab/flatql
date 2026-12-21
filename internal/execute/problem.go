package execute

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/AbsintheLab/flatql/internal/wire"
)

// problemFields holds the struct field indexes of the RFC 9457 members of one error
// type; nil means the type is not a problem.
type problemFields struct {
	typ, title, detail, instance, status []int
}

// problemTypes caches fieldsOf per error type. Error types are only known when an
// error happens, so each is analyzed once, on first use, not at registration.
var problemTypes sync.Map // reflect.Type -> *problemFields

// problem turns an error into a problem. The first error of the unwrap chain that
// carries the RFC 9457 json tags is shown as built: the user wrote it for clients.
// Any other error is internal, and its message is shown only in dev mode.
func (r *run) problem(err error) wire.Error {
	for e := err; e != nil; e = errors.Unwrap(e) {
		v := reflect.ValueOf(e)
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				continue
			}
			v = v.Elem()
		}
		if v.Kind() != reflect.Struct {
			continue
		}
		if pf := fieldsOf(v.Type()); pf != nil {
			return pf.read(v)
		}
	}
	return r.internal(err.Error())
}

func fieldsOf(t reflect.Type) *problemFields {
	if cached, ok := problemTypes.Load(t); ok {
		return cached.(*problemFields)
	}
	var pf problemFields
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		switch k := sf.Type.Kind(); {
		case name == "status" && (k >= reflect.Int && k <= reflect.Uint64):
			pf.status = sf.Index
		case k != reflect.String:
		case name == "type":
			pf.typ = sf.Index
		case name == "title":
			pf.title = sf.Index
		case name == "detail":
			pf.detail = sf.Index
		case name == "instance":
			pf.instance = sf.Index
		}
	}
	result := &pf
	if pf.status == nil {
		result = nil
	}
	problemTypes.Store(t, result)
	return result
}

// Valid HTTP statuses; anything else is reported as 500.
const (
	minStatus = 100
	maxStatus = 599
)

func (pf *problemFields) read(v reflect.Value) wire.Error {
	text := func(index []int) string {
		if index == nil {
			return ""
		}
		return v.FieldByIndex(index).String()
	}
	sv := v.FieldByIndex(pf.status)
	status := int64(0)
	if sv.CanInt() {
		status = sv.Int()
	} else if u := sv.Uint(); u <= maxStatus {
		status = int64(u)
	}
	if status < minStatus || status > maxStatus {
		status = 500
	}
	return wire.Error{
		Type:     text(pf.typ),
		Title:    text(pf.title),
		Status:   int32(status),
		Detail:   text(pf.detail),
		Instance: text(pf.instance),
	}
}

// internal is a 500 problem; detail is a server message, shown only in dev mode.
func (r *run) internal(detail string) wire.Error {
	e := wire.Error{Title: "Internal Server Error", Status: 500}
	if r.dev {
		e.Detail = detail
	}
	return e
}

// badRequest is a 400 problem. Its detail describes the client's own request, so it is
// shown in every mode.
func badRequest(detail string, path []string) wire.Error {
	return wire.Error{Title: "Bad Request", Status: 400, Detail: detail, Path: path}
}

func withPath(e wire.Error, path []string) wire.Error {
	e.Path = slices.Clone(path)
	return e
}
