package reflection

import (
	"strings"
	"unicode"
)

// lowerCamel lowers the leading run of upper-case letters. In a run longer than one
// that is followed by more text, the last capital starts the next word:
// "HTTPStatus" becomes "httpStatus", "ID" becomes "id".
func lowerCamel(name string) string {
	runes := []rune(name)
	n := 0
	for n < len(runes) && unicode.IsUpper(runes[n]) {
		n++
	}
	if n > 1 && n < len(runes) && unicode.IsLower(runes[n]) {
		n--
	}
	for i := range n {
		runes[i] = unicode.ToLower(runes[i])
	}
	return string(runes)
}

// validName reports whether name matches the GraphQL name grammar
// [_A-Za-z][_0-9A-Za-z]*.
func validName(name string) bool {
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		return false
	}
	return strings.IndexFunc(name, func(r rune) bool {
		return r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	}) < 0
}
