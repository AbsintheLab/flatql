package wire

import (
	"encoding/json"
	"reflect"
	"strconv"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// jsonError has Error's fields in the same order, so an Error converts to it directly.
type jsonError struct {
	Type     string   `json:"type,omitempty"`
	Title    string   `json:"title,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	Instance string   `json:"instance,omitempty"`
	Status   int32    `json:"status"`
	Path     []string `json:"path,omitempty"`
}

type jsonResponse struct {
	Data   map[string]any `json:"data,omitempty"`
	Errors []jsonError    `json:"errors,omitempty"`
}

// JSON writes the responses as {"responses":[{"data":…,"errors":…}]}, the dev-mode
// fallback of FR-17. It follows the selection like Encode: unselected fields, nil
// optionals and failed resolver fields are absent. Map keys come out sorted, which is
// enough for a format meant for reading during development.
func JSON(responses []Response, lookup Lookup) ([]byte, error) {
	out := make([]jsonResponse, len(responses))
	for i, r := range responses {
		if r.Data != nil {
			out[i].Data = make(map[string]any, len(r.Data))
			for _, root := range r.Data {
				v, ok := present(root.Value, root.Op.DataOptional)
				if !ok {
					continue
				}
				val, err := jsonValue(&root.Op.Data, v, root.Selection, lookup, root.Op.Name)
				if err != nil {
					return nil, err
				}
				out[i].Data[root.Op.Name] = val
			}
		}
		for _, e := range r.Errors {
			out[i].Errors = append(out[i].Errors, jsonError(e))
		}
	}
	return json.Marshal(struct {
		Responses []jsonResponse `json:"responses"`
	}{out})
}

func jsonValue(typ *reflection.Type, v reflect.Value, sel []Selection, lookup Lookup, path string) (any, error) {
	switch {
	case typ.Text:
		b, err := marshalText(v)
		return string(b), err
	case typ.Kind == reflection.KindTable:
		m := make(map[string]any, len(sel))
		for _, s := range sel {
			f := s.Field
			fpath := join(path, f.Name)
			fv, err := fieldValue(f, v, lookup)
			if err != nil {
				return nil, at(fpath, err)
			}
			if !fv.IsValid() {
				continue // a failed resolver field; its error is in the response
			}
			if fv, ok := present(fv, f.Optional); ok {
				if m[f.Name], err = jsonValue(&f.Type, fv, s.Children, lookup, fpath); err != nil {
					return nil, err
				}
			}
		}
		return m, nil
	case typ.Kind == reflection.KindVector && typ.Elem.Kind == reflection.KindTable:
		list := make([]any, v.Len())
		for i := range list {
			ev, ok := present(v.Index(i), typ.Nullable)
			if !ok {
				continue // a nil []*T element is null
			}
			val, err := jsonValue(typ.Elem, ev, sel, lookup, path+"."+strconv.Itoa(i))
			if err != nil {
				return nil, err
			}
			list[i] = val
		}
		return list, nil
	default:
		// encoding/json already writes scalars, strings, []byte (base64) and vectors.
		return v.Interface(), nil
	}
}

// present follows an optional pointer; ok is false for nil, which JSON omits.
func present(v reflect.Value, optional bool) (reflect.Value, bool) {
	if !optional {
		return v, true
	}
	if v.IsNil() {
		return reflect.Value{}, false
	}
	return v.Elem(), true
}
