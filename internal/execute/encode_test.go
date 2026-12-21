package execute

import (
	"context"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/wire"
)

// Readers over the official flatbuffers.Table API: an oracle independent of package wire.

func slot(id uint16) flatbuffers.VOffsetT { return flatbuffers.VOffsetT(4 + 2*id) }

func rootTable(buf []byte) *flatbuffers.Table {
	return &flatbuffers.Table{Bytes: buf, Pos: flatbuffers.UOffsetT(binary.LittleEndian.Uint32(buf))}
}

func childTable(t *flatbuffers.Table, id uint16) *flatbuffers.Table {
	off := t.Offset(slot(id))
	if off == 0 {
		return nil
	}
	return &flatbuffers.Table{Bytes: t.Bytes, Pos: t.Indirect(t.Pos + flatbuffers.UOffsetT(off))}
}

func vectorLen(t *flatbuffers.Table, id uint16) int {
	off := t.Offset(slot(id))
	if off == 0 {
		return -1
	}
	return t.VectorLen(flatbuffers.UOffsetT(off))
}

func vectorTable(t *flatbuffers.Table, id uint16, i int) *flatbuffers.Table {
	start := t.Vector(flatbuffers.UOffsetT(t.Offset(slot(id)))) + flatbuffers.UOffsetT(i*4)
	return &flatbuffers.Table{Bytes: t.Bytes, Pos: t.Indirect(start)}
}

func str(t *flatbuffers.Table, id uint16) string {
	off := t.Offset(slot(id))
	if off == 0 {
		return ""
	}
	return string(t.ByteVector(t.Pos + flatbuffers.UOffsetT(off)))
}

func TestResultEncode(t *testing.T) {
	t.Run("resolver values come from the memo", func(t *testing.T) {
		fx := newFixture(t)
		res := mustExecute(t, fx.executor(false), context.Background(),
			query(fx.root(false, "users", nil, sel(fx.user, "name"), sel(fx.user, "posts", sel(fx.post, "title")))))
		buf, err := res.Encode()
		if err != nil {
			t.Fatal(err)
		}
		data := childTable(vectorTable(rootTable(buf), 0, 0), 0)
		users := fx.schema.Queries["users"].ID
		var got []string
		for i := range vectorLen(data, users) {
			u := vectorTable(data, users, i)
			for j := range vectorLen(u, 3) { // posts: User slot 3, after id, name, friend
				got = append(got, str(u, 1)+":"+str(vectorTable(u, 3, j), 0))
			}
		}
		if want := "ann:ann-1 ann:ann-2 bob:bob-1 bob:bob-2 cid:cid-1 cid:cid-2"; strings.Join(got, " ") != want {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("failed resolver field is absent", func(t *testing.T) {
		fx := newFixture(t)
		res := mustExecute(t, fx.executor(false), context.Background(),
			query(fx.root(false, "users", nil, sel(fx.user, "name"), sel(fx.user, "bad", sel(fx.post, "title")))))
		buf, err := res.Encode()
		if err != nil {
			t.Fatal(err)
		}
		response := vectorTable(rootTable(buf), 0, 0)
		u := vectorTable(childTable(response, 0), fx.schema.Queries["users"].ID, 0)
		if str(u, 1) != "ann" || u.Offset(slot(field(fx.user, "bad").ID)) != 0 {
			t.Fatal("want name present and bad absent")
		}
		if n := vectorLen(response, 1); n != 3 {
			t.Fatalf("%d errors, want 3", n)
		}
	})

	for _, dev := range []bool{false, true} {
		t.Run("encoding failure isolated", func(t *testing.T) {
			fx := newFixture(t)
			res := mustExecute(t, fx.executor(dev), context.Background(),
				query(fx.root(false, "nullable", nil, sel(fx.user, "name")), fx.root(false, "users", nil, sel(fx.user, "name"))),
				query(fx.root(false, "users", nil, sel(fx.user, "id"))))

			isolated := res.isolate()
			first := isolated[0]
			if got := rootNames(first); got != "users" {
				t.Fatalf("roots %q: nullable must be dropped, users kept", got)
			}
			detail := ""
			if dev {
				detail = "nullable.1: nil element in a vector"
			}
			want := []wire.Error{{Title: "Internal Server Error", Status: 500, Detail: detail, Path: []string{"nullable"}}}
			if !reflect.DeepEqual(first.Errors, want) {
				t.Fatalf("errors %+v, want %+v", first.Errors, want)
			}
			if rootNames(isolated[1]) != "users" || isolated[1].Errors != nil {
				t.Fatalf("other operation changed: %+v", isolated[1])
			}
			if rootNames(res.Responses[0]) != "nullable users" {
				t.Fatal("isolate must not modify Result.Responses")
			}

			buf, err := res.Encode()
			if err != nil {
				t.Fatal(err)
			}
			if n := vectorLen(rootTable(buf), 0); n != 2 {
				t.Fatalf("%d responses, want 2", n)
			}
		})
	}
}
