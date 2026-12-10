package resolve

import (
	"errors"
	"testing"
)

func TestScanFindsReferencesAndEscapes(t *testing.T) {
	input := []byte(`a: ans:payments/dev/main#db-password|b64|split(,).1 b: \ans:payments/dev/main#x c: ans:payments/dev/main#port|int`)
	tokens, err := scanText(input, false, "", "")
	if err != nil {
		t.Fatalf("scanText: %v", err)
	}
	if len(tokens) != 3 {
		t.Fatalf("tokens = %d, want 3", len(tokens))
	}
	if tokens[0].ref == nil || tokens[0].ref.Key() != "payments/dev/main#db-password" {
		t.Fatalf("first token = %+v", tokens[0])
	}
	if len(tokens[0].ref.Ops) != 2 || tokens[0].ref.Ops[0].Name != "b64" || tokens[0].ref.Ops[1].Selector != 1 {
		t.Fatalf("ops = %+v", tokens[0].ref.Ops)
	}
	if tokens[1].ref != nil || tokens[1].literal != "ans:" {
		t.Fatalf("escape token = %+v", tokens[1])
	}
	if tokens[2].ref == nil || tokens[2].ref.Key() != "payments/dev/main#port" {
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
		{"old syntax", `ans:payments#field`, CodeInvalidReference},
		{"missing secret", `ans:payments/#field`, CodeInvalidReference},
		{"missing field hash", `ans:payments/dev/main`, CodeInvalidReference},
		{"uppercase project", `ans:Payments/main#field`, CodeInvalidReference},
		{"uppercase secret", `ans:payments/Main#field`, CodeInvalidReference},
		{"no field", `ans:payments/dev/main#`, CodeInvalidReference},
		{"unknown op", `ans:p/dev/main#f|nope`, CodeUnsupportedOp},
		{"arg on no-arg op", `ans:p/dev/main#f|b64(x)`, CodeInvalidOpArgument},
		{"selector on no-arg op", `ans:p/dev/main#f|b64.1`, CodeInvalidOpArgument},
		{"split without selector", `ans:p/dev/main#f|split(,)`, CodeInvalidOpArgument},
		{"split without separator", `ans:p/dev/main#f|split().0`, CodeInvalidOpArgument},
		{"empty selector", `ans:p/dev/main#f|split(,).`, CodeInvalidOpArgument},
		{"unbalanced arg", `ans:p/dev/main#f|jsonPath(.a`, CodeInvalidOpArgument},
		{"path without arg", `ans:p/dev/main#f|jsonPath`, CodeInvalidOpArgument},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := scanText([]byte(tt.input), false, "", "")
			var typed *Error
			if !errors.As(err, &typed) || typed.Code != tt.code {
				t.Fatalf("got %v, want code %s", err, tt.code)
			}
		})
	}
}

func TestScanAcceptsMixedCaseField(t *testing.T) {
	tokens, err := scanText([]byte(`ans:payments/dev/main#appType ans:payments/dev/main#ApiKey`), false, "", "")
	if err != nil {
		t.Fatalf("scanText: %v", err)
	}
	if len(tokens) != 2 {
		t.Fatalf("tokens = %d, want 2", len(tokens))
	}
	if tokens[0].ref == nil || tokens[0].ref.Field != "appType" {
		t.Fatalf("first token = %+v", tokens[0])
	}
	if tokens[1].ref == nil || tokens[1].ref.Field != "ApiKey" {
		t.Fatalf("second token = %+v", tokens[1])
	}
}

func TestScanAcceptsWrappedReference(t *testing.T) {
	input := []byte(`a: <ans:payments/dev/config#bundle|jsonPath(.db.port)> b: \<ans:payments/dev/config#literal>`)
	tokens, err := scanText(input, false, "", "")
	if err != nil {
		t.Fatalf("scanText: %v", err)
	}
	if len(tokens) != 2 {
		t.Fatalf("tokens = %d, want 2", len(tokens))
	}
	if tokens[0].ref == nil || tokens[0].ref.Key() != "payments/dev/config#bundle" || len(tokens[0].ref.Ops) != 1 {
		t.Fatalf("first token = %+v", tokens[0])
	}
	if tokens[1].ref != nil || tokens[1].literal != "<ans:" {
		t.Fatalf("escape token = %+v", tokens[1])
	}
}

func TestScanRejectsUnclosedWrappedReference(t *testing.T) {
	_, err := scanText([]byte(`a: <ans:payments/dev/config#bundle`), false, "", "")
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeInvalidReference {
		t.Fatalf("got %v, want %v", err, CodeInvalidReference)
	}
}

func TestScanAcceptsArguments(t *testing.T) {
	input := []byte(`v: ans:p/dev/main#f|jsonPath(.db.host)|split(;).0`)
	tokens, err := scanText(input, false, "", "")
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
