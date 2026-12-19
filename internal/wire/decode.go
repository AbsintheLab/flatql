package wire

import (
	"bytes"
	"encoding"
	"fmt"
	"math"
	"reflect"
	"strconv"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// Decode reads the root table of buf as a value of p's type. buf is untrusted: any
// malformed input returns an error. Strings and bytes are copied, because servers
// such as fasthttp reuse request buffers.
func Decode(buf []byte, p *reflection.Plan) (reflect.Value, error) {
	r := &reader{buf: buf}
	pos, err := r.deref(0)
	if err != nil {
		return reflect.Value{}, fmt.Errorf("root: %w", err)
	}
	v := reflect.New(p.Go).Elem()
	if err := r.decodeTable(pos, p, v, p.Name); err != nil {
		return reflect.Value{}, err
	}
	return v, nil
}

func (r *reader) decodeTable(pos int, p *reflection.Plan, v reflect.Value, path string) error {
	if err := r.enter(path); err != nil {
		return err
	}
	defer r.leave()
	if err := r.reserve(1, path); err != nil {
		return err
	}
	t, err := r.table(pos)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := r.unknownSlots(t, p, path); err != nil {
		return err
	}

	for i := range p.Fields {
		f := &p.Fields[i]
		off, ok := r.slot(t, int(f.ID))
		if f.Index == nil || !ok {
			continue
		}
		fpath := join(path, f.Name)
		size := flatbuffers.SizeUOffsetT
		if isScalar(f.Type.Kind) {
			size = scalarSize(f.Type.Kind)
		}
		if off+size > t.size {
			return fmt.Errorf("%s: field outside its table", fpath)
		}
		fv := v.FieldByIndex(f.Index)
		if f.Optional {
			ptr := reflect.New(fv.Type().Elem())
			fv.Set(ptr)
			fv = ptr.Elem()
		}
		if err := r.value(&f.Type, t.pos+off, fv, fpath); err != nil {
			return err
		}
	}
	return nil
}

// unknownSlots rejects values in slots that are not struct fields of the plan, like
// GraphQL rejects unknown arguments.
func (r *reader) unknownSlots(t table, p *reflection.Plan, path string) error {
	for id := 0; 4+2*id+2 <= t.vtSize; id++ {
		if _, ok := r.slot(t, id); ok && !hasSlot(p, id) {
			return fmt.Errorf("%s: slot %d is not a field of %s", path, id, p.Name)
		}
	}
	return nil
}

// shortcut: linear scan, O(fields × slots) per table; add a per-plan ID index if benchmarks ask.
func hasSlot(p *reflection.Plan, id int) bool {
	for _, f := range p.Fields {
		if f.Index != nil && int(f.ID) == id {
			return true
		}
	}
	return false
}

func (r *reader) value(typ *reflection.Type, pos int, v reflect.Value, path string) error {
	if isScalar(typ.Kind) {
		if err := r.scalar(typ.Kind, pos, v); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	}
	target, err := r.deref(pos)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	switch typ.Kind {
	case reflection.KindString:
		s, err := r.str(target)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !typ.Text {
			v.SetString(string(s))
			return nil
		}
		if err := v.Addr().Interface().(encoding.TextUnmarshaler).UnmarshalText(bytes.Clone(s)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	case reflection.KindVector:
		return r.vector(typ, target, v, path)
	default:
		return r.decodeTable(target, typ.Table, v, path)
	}
}

func (r *reader) vector(typ *reflection.Type, pos int, v reflect.Value, path string) error {
	if err := r.enter(path); err != nil {
		return err
	}
	defer r.leave()

	n32, err := r.u32(pos)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	n, start := int(n32), pos+4
	elem := typ.Elem
	scalar := isScalar(elem.Kind)
	size := flatbuffers.SizeUOffsetT
	if scalar {
		size = scalarSize(elem.Kind)
	}
	// Checked before allocating: the declared length must fit in the remaining bytes.
	if err := r.check(uint64(start), uint64(n32)*uint64(size)); err != nil {
		return fmt.Errorf("%s: vector of %d elements: %w", path, n, err)
	}
	if typ.FixedLen > 0 && n != typ.FixedLen {
		return fmt.Errorf("%s: fixed array needs %d elements, got %d", path, typ.FixedLen, n)
	}
	switch {
	case elem.Kind == reflection.KindString:
		err = r.reserve(n, path)
	case !scalar:
		err = r.fits(n, path) // tables take their own share when decoded
	}
	if err != nil {
		return err
	}

	if v.Kind() == reflect.Slice {
		if elem.Kind == reflection.KindUByte && v.Type().Elem().Kind() == reflect.Uint8 {
			v.SetBytes(bytes.Clone(r.buf[start : start+n]))
			return nil
		}
		v.Set(reflect.MakeSlice(v.Type(), n, n))
	}
	for i := range n {
		ev := v.Index(i)
		if typ.Nullable {
			ptr := reflect.New(ev.Type().Elem())
			ev.Set(ptr)
			ev = ptr.Elem()
		}
		if err := r.value(elem, start+i*size, ev, path+"."+strconv.Itoa(i)); err != nil {
			return err
		}
	}
	return nil
}

func (r *reader) scalar(k reflection.Kind, pos int, v reflect.Value) error {
	switch scalarSize(k) {
	case 1:
		b, err := r.u8(pos)
		if err != nil {
			return err
		}
		switch k {
		case reflection.KindBool:
			v.SetBool(b != 0)
		case reflection.KindByte:
			v.SetInt(int64(int8(b)))
		default:
			v.SetUint(uint64(b))
		}
	case 2:
		u, err := r.u16(pos)
		if err != nil {
			return err
		}
		if k == reflection.KindShort {
			v.SetInt(int64(int16(u)))
		} else {
			v.SetUint(uint64(u))
		}
	case 4:
		u, err := r.u32(pos)
		if err != nil {
			return err
		}
		switch k {
		case reflection.KindInt:
			v.SetInt(int64(int32(u)))
		case reflection.KindFloat:
			v.SetFloat(float64(math.Float32frombits(u)))
		default:
			v.SetUint(uint64(u))
		}
	default:
		u, err := r.u64(pos)
		if err != nil {
			return err
		}
		switch k {
		case reflection.KindLong:
			v.SetInt(int64(u))
		case reflection.KindDouble:
			v.SetFloat(math.Float64frombits(u))
		default:
			v.SetUint(u)
		}
	}
	return nil
}
