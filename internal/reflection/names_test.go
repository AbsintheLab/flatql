package reflection

import "testing"

func TestLowerCamel(t *testing.T) {
	cases := map[string]string{
		"ID":         "id",
		"UserID":     "userID",
		"HTTPStatus": "httpStatus",
		"Name":       "name",
		"name":       "name",
		"A":          "a",
		"URL":        "url",
		"X1":         "x1",
		"":           "",
	}
	for in, want := range cases {
		if got := lowerCamel(in); got != want {
			t.Errorf("lowerCamel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidName(t *testing.T) {
	valid := []string{"a", "_", "userID", "_x9", "A_B"}
	invalid := []string{"", "9a", "a-b", "a b", "a.b", "é"}
	for _, n := range valid {
		if !validName(n) {
			t.Errorf("validName(%q) = false, want true", n)
		}
	}
	for _, n := range invalid {
		if validName(n) {
			t.Errorf("validName(%q) = true, want false", n)
		}
	}
}
