package resolve

import (
	"errors"
	"testing"
)

func TestScanFindsReferencesAndEscapes(t *testing.T) {
	input := []byte(`a: ans:payments#db-password|b64|split(,).1 b: \ans:payments#x c: ans:payments#port|int`)
	tokens, err := scanText(input, false, "")
	if err != nil {
		t.Fatalf("scanText: %v", err)
	}
	if len(tokens) != 3 {
		t.Fatalf("tokens = %d, want 3", len(tokens))
	}
	if tokens[0].ref == nil || tokens[0].ref.Key() != "payments#db-password" {
		t.Fatalf("first token = %+v", tokens[0])
	}
	if len(tokens[0].ref.Ops) != 2 || tokens[0].ref.Ops[0].Name != "b64" || tokens[0].ref.Ops[1].Selector != 1 {
		t.Fatalf("ops = %+v", tokens[0].ref.Ops)
	}
	if tokens[1].ref != nil || tokens[1].literal != "ans:" {
		t.Fatalf("escape token = %+v", tokens[1])
	}
	if tokens[2].ref == nil || tokens[2].ref.Key() != "payments#port" {
		t.Fatalf("third token = %+v", tokens[2])
	}
}

func TestScanRejectsMalformed(t *testing.T) {
	cases := []struct {
		name  string
		input string
		code  string
	}{
		{"no hash", `ans:payments`, CodeInvalidReference},
		{"uppercase project", `ans:Payments#field`, CodeInvalidReference},
		{"no field", `ans:payments#`, CodeInvalidReference},
		{"unknown op", `ans:p#f|nope`, CodeUnsupportedOp},
		{"arg on no-arg op", `ans:p#f|b64(x)`, CodeInvalidOpArgument},
		{"selector on no-arg op", `ans:p#f|b64.1`, CodeInvalidOpArgument},
		{"split without selector", `ans:p#f|split(,)`, CodeInvalidOpArgument},
		{"split without separator", `ans:p#f|split().0`, CodeInvalidOpArgument},
		{"empty selector", `ans:p#f|split(,).`, CodeInvalidOpArgument},
		{"unbalanced arg", `ans:p#f|jsonPath(.a`, CodeInvalidOpArgument},
		{"path without arg", `ans:p#f|jsonPath`, CodeInvalidOpArgument},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := scanText([]byte(tt.input), false, "")
			var typed *Error
			if !errors.As(err, &typed) || typed.Code != tt.code {
				t.Fatalf("got %v, want code %s", err, tt.code)
			}
		})
	}
}

func TestScanAcceptsArguments(t *testing.T) {
	input := []byte(`v: ans:p#f|jsonPath(.db.host)|split(;).0`)
	tokens, err := scanText(input, false, "")
	if err != nil {
		t.Fatalf("scanText: %v", err)
	}
	if len(tokens) != 1 || len(tokens[0].ref.Ops) != 2 {
		t.Fatalf("tokens = %+v", tokens)
	}
	if tokens[0].ref.Ops[0].Arg != ".db.host" {
		t.Fatalf("arg = %q", tokens[0].ref.Ops[0].Arg)
	}
	if tokens[0].ref.Ops[1].Arg != ";" || tokens[0].ref.Ops[1].Selector != 0 {
		t.Fatalf("split op = %+v", tokens[0].ref.Ops[1])
	}
}
