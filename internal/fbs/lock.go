package fbs

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Field is one field of a parsed schema, keyed by "namespace.Table.field".
type Field struct {
	ID   int
	Type string // as written, plus " length N" for a fixed-length vector
}

var (
	tableLine = regexp.MustCompile(`^table (\w+) \{(?:\s*//.*)?$`)
	fieldLine = regexp.MustCompile(`^(\w+): (.+?) \(id: (\d+)((?:, [^)]*)?)\);(?:\s*//\s*(.*))?$`)
	lengthOf  = regexp.MustCompile(`^length (\d+)$`)
)

// Parse reads text in the shape Write produces. Comments, root_type and deprecated
// placeholders are skipped; any other line out of that shape is an error with its
// line number, so a hand-edited lock fails loudly instead of comparing wrong.
func Parse(text string) (map[string]Field, error) {
	fields := map[string]Field{}
	ns, table, tableAt := "", "", 0
	for i, raw := range strings.Split(text, "\n") {
		n := i + 1
		line := strings.TrimSpace(raw)
		switch {
		case line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "root_type "):
		case strings.HasPrefix(line, "namespace ") && strings.HasSuffix(line, ";"):
			if table != "" {
				return nil, fmt.Errorf("line %d: namespace inside table %s", n, table)
			}
			ns = strings.TrimSuffix(strings.TrimPrefix(line, "namespace "), ";")
		case tableLine.MatchString(line):
			if ns == "" || table != "" {
				return nil, fmt.Errorf("line %d: table outside a namespace or inside another table", n)
			}
			table, tableAt = tableLine.FindStringSubmatch(line)[1], n
		case line == "}":
			if table == "" {
				return nil, fmt.Errorf("line %d: } outside a table", n)
			}
			table = ""
		default:
			m := fieldLine.FindStringSubmatch(line)
			if m == nil || table == "" {
				return nil, fmt.Errorf("line %d: not a field of a table: %q", n, line)
			}
			if strings.Contains(m[4], "deprecated") {
				continue // a placeholder for a gap, not a field
			}
			id, err := strconv.Atoi(m[3])
			if err != nil {
				return nil, fmt.Errorf("line %d: id %s: %w", n, m[3], err)
			}
			typ := m[2]
			if l := lengthOf.FindStringSubmatch(m[5]); l != nil {
				// The decoder checks fixed lengths, so the length is part of the type.
				typ += " length " + l[1]
			}
			key := ns + "." + table + "." + m[1]
			if _, dup := fields[key]; dup {
				return nil, fmt.Errorf("line %d: %s is declared twice", n, key)
			}
			fields[key] = Field{ID: id, Type: typ}
		}
	}
	if table != "" {
		return nil, fmt.Errorf("line %d: table %s is not closed", tableAt, table)
	}
	return fields, nil
}

// Compare lists what breaks clients built against old: a field removed (a rename
// included), a changed ID, a changed type. added lists the fields current adds.
// Both are sorted, so failures read the same on every run.
func Compare(old, current map[string]Field) (broken, added []string) {
	for _, key := range slices.Sorted(maps.Keys(old)) {
		was := old[key]
		now, ok := current[key]
		if !ok {
			broken = append(broken, key+": removed")
			continue
		}
		if was.ID != now.ID {
			broken = append(broken, fmt.Sprintf("%s: id %d -> %d", key, was.ID, now.ID))
		}
		if was.Type != now.Type {
			broken = append(broken, fmt.Sprintf("%s: type %s -> %s", key, was.Type, now.Type))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(current)) {
		if _, ok := old[key]; !ok {
			added = append(added, key)
		}
	}
	return broken, added
}
