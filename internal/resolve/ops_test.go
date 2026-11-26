package resolve

import (
	"errors"
	"testing"
)

func TestApplyTable(t *testing.T) {
	cases := []struct {
		name  string
		value string
		ops   []Op
		want  string
	}{
		{"b64", "secret", []Op{{Name: "b64"}}, "c2VjcmV0"},
		{"url", "a b/c", []Op{{Name: "url"}}, "a%20b%2Fc"},
		{"json", `a"b`, []Op{{Name: "json"}}, `a\"b`},
		{"int", " 0042 ", []Op{{Name: "int"}}, "42"},
		{"float", "1.500", []Op{{Name: "float"}}, "1.5"},
		{"bool", "TRUE", []Op{{Name: "bool"}}, "true"},
		{"sha256sum", "abc", []Op{{Name: "sha256sum"}}, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"jsonParse", ` { "a" : 1 } `, []Op{{Name: "jsonParse"}}, `{"a":1}`},
		{"jsonPath", `{"db":{"host":"h","ports":[5432]}}`, []Op{{Name: "jsonPath", Arg: ".db.ports.0"}}, "5432"},
		{"yamlPath", "spec:\n  port: 8080\n", []Op{{Name: "yamlPath", Arg: ".spec.port"}}, "8080"},
		{"split", "a;b;c", []Op{{Name: "split", Arg: ";", Selector: 1, HasSel: true}}, "b"},
		{"chain", "a b", []Op{{Name: "url"}, {Name: "b64"}}, "YSUyMGI="},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Apply(tt.value, tt.ops)
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestApplyErrors(t *testing.T) {
	cases := []struct {
		name  string
		value string
		ops   []Op
		code  string
	}{
		{"bad int", "x", []Op{{Name: "int"}}, CodeInvalidOpArgument},
		{"bad json", "{", []Op{{Name: "jsonParse"}}, CodeInvalidOpArgument},
		{"path miss", `{"a":1}`, []Op{{Name: "jsonPath", Arg: ".b"}}, CodeInvalidOpArgument},
		{"index out of range", "a;b", []Op{{Name: "split", Arg: ";", Selector: 5, HasSel: true}}, CodeIndexOutOfRange},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Apply(tt.value, tt.ops)
			var typed *Error
			if !errors.As(err, &typed) || typed.Code != tt.code {
				t.Fatalf("got %v, want %s", err, tt.code)
			}
		})
	}
}
