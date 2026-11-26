package model

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidNames(t *testing.T) {
	projectTests := []struct {
		name  string
		value string
		valid bool
	}{
		{"simple", "payments", true},
		{"with dot and dash", "pay-ments.v2", true},
		{"leading dash", "-payments", false},
		{"uppercase", "Payments", false},
		{"too long", strings.Repeat("a", 64), false},
		{"slash", "pay/ments", false},
		{"empty", "", false},
	}
	for _, tt := range projectTests {
		t.Run("project "+tt.name, func(t *testing.T) {
			if got := ValidProject(tt.value); got != tt.valid {
				t.Fatalf("ValidProject(%q) = %v, want %v", tt.value, got, tt.valid)
			}
		})
	}

	nameTests := []struct {
		name  string
		value string
		valid bool
	}{
		{"simple", "db-password", true},
		{"with dot and underscore", "db.pass_word", true},
		{"empty", "", false},
		{"uppercase", "DB_PASSWORD", false},
		{"hash", "db#password", false},
		{"slash", "db/password", false},
		{"space", "db password", false},
	}
	for _, tt := range nameTests {
		t.Run("secret "+tt.name, func(t *testing.T) {
			if got := ValidSecret(tt.value); got != tt.valid {
				t.Fatalf("ValidSecret(%q) = %v, want %v", tt.value, got, tt.valid)
			}
		})
		t.Run("field "+tt.name, func(t *testing.T) {
			if got := ValidField(tt.value); got != tt.valid {
				t.Fatalf("ValidField(%q) = %v, want %v", tt.value, got, tt.valid)
			}
		})
	}
}

func TestAADIsStable(t *testing.T) {
	got := string(AAD("store-1", "payments", 3))
	want := "ans:v1|store-1|payments|3"
	if got != want {
		t.Fatalf("AAD = %q, want %q", got, want)
	}
	if string(AAD("store-2", "payments", 3)) == got {
		t.Fatal("AAD must change with the store id")
	}
	if string(AAD("store-1", "other", 3)) == got {
		t.Fatal("AAD must change with the project")
	}
	if string(AAD("store-1", "payments", 4)) == got {
		t.Fatal("AAD must change with the revision")
	}
}

func TestValidateValue(t *testing.T) {
	if err := ValidateValue(""); !errors.Is(err, ErrEmptyValue) {
		t.Fatalf("empty value: got %v", err)
	}
	if err := ValidateValue(strings.Repeat("x", MaxValueBytes+1)); !errors.Is(err, ErrValueTooLarge) {
		t.Fatalf("oversized value: got %v", err)
	}
	if err := ValidateValue("ok"); err != nil {
		t.Fatalf("valid value: %v", err)
	}
}

func TestNewDocumentAndSecret(t *testing.T) {
	doc := NewDocument("payments")
	if doc.Schema != 2 {
		t.Fatalf("schema = %d, want 2", doc.Schema)
	}
	if doc.Revision != 1 || doc.Secrets == nil {
		t.Fatalf("unexpected empty document: %+v", doc)
	}
	secret := NewSecret(time.Unix(1, 0))
	if secret.Revision != 1 || secret.Fields == nil || secret.UpdatedAt.IsZero() {
		t.Fatalf("unexpected empty secret: %+v", secret)
	}
}

func TestDocumentRoundTripAndValidate(t *testing.T) {
	doc := NewDocument("payments")
	doc.Revision = 4
	secret := NewSecret(time.Unix(0, 0))
	secret.Revision = 2
	secret.Fields["db-password"] = FieldEntry{Value: "s3cr3t", UpdatedAt: time.Unix(0, 0).UTC()}
	doc.Secrets["database"] = secret

	b, err := doc.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	if _, ok := raw["secrets"]; !ok {
		t.Fatalf("marshaled document has no secrets: %s", b)
	}
	if _, ok := raw["fields"]; ok {
		t.Fatalf("marshaled document still has a top-level fields map: %s", b)
	}

	parsed, err := ParseDocument(b)
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	if err := parsed.Validate("payments", 4); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if parsed.Secrets["database"].Fields["db-password"].Value != "s3cr3t" {
		t.Fatalf("value lost in round-trip: %+v", parsed.Secrets)
	}
}

func TestDocumentValidateRejectsMismatch(t *testing.T) {
	doc := NewDocument("payments")
	doc.Revision = 2
	secret := NewSecret(time.Unix(0, 0))
	doc.Secrets["database"] = secret

	tests := []struct {
		name     string
		project  string
		revision uint64
	}{
		{"wrong project", "other", 2},
		{"wrong revision", "payments", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := doc.Validate(tt.project, tt.revision); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("got %v, want ErrCorrupt", err)
			}
		})
	}

	emptyField := NewDocument("payments")
	emptySecret := NewSecret(time.Unix(0, 0))
	emptySecret.Fields["empty"] = FieldEntry{}
	emptyField.Secrets["database"] = emptySecret
	if err := emptyField.Validate("payments", 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("empty field value: got %v, want ErrCorrupt", err)
	}

	badSecret := NewDocument("payments")
	badSecret.Secrets["bad/name"] = NewSecret(time.Unix(0, 0))
	if err := badSecret.Validate("payments", 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("invalid secret name: got %v, want ErrCorrupt", err)
	}

	badField := NewDocument("payments")
	badFieldSecret := NewSecret(time.Unix(0, 0))
	badFieldSecret.Fields["bad/name"] = FieldEntry{Value: "x"}
	badField.Secrets["database"] = badFieldSecret
	if err := badField.Validate("payments", 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("invalid field name: got %v, want ErrCorrupt", err)
	}

	badRevision := NewDocument("payments")
	badRevision.Revision = 1
	badRevisionSecret := NewSecret(time.Unix(0, 0))
	badRevisionSecret.Revision = 2
	badRevision.Secrets["database"] = badRevisionSecret
	if err := badRevision.Validate("payments", 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("secret revision above document: got %v, want ErrCorrupt", err)
	}
}

func TestDocumentRejectsSchemaOne(t *testing.T) {
	doc := NewDocument("payments")
	doc.Schema = 1
	if err := doc.Validate("payments", 1); !errors.Is(err, ErrSchemaUnsupported) {
		t.Fatalf("got %v, want ErrSchemaUnsupported", err)
	}
}

func TestDocumentSizeLimit(t *testing.T) {
	doc := NewDocument("payments")
	secret := NewSecret(time.Unix(0, 0))
	secret.Fields["big"] = FieldEntry{Value: strings.Repeat("x", MaxDocumentBytes+1)}
	doc.Secrets["database"] = secret
	if _, err := doc.Marshal(); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("got %v, want ErrDocumentTooLarge", err)
	}
}

func TestParseDocumentCorrupt(t *testing.T) {
	if _, err := ParseDocument([]byte("{not json")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("got %v, want ErrCorrupt", err)
	}
}

func TestDocumentPreservesArbitraryText(t *testing.T) {
	value := "line1\nline2|quote\"end é🔐"
	doc := NewDocument("payments")
	secret := NewSecret(time.Unix(0, 0))
	secret.Fields["note"] = FieldEntry{Value: value}
	doc.Secrets["database"] = secret

	raw, err := doc.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	parsed, err := ParseDocument(raw)
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	if got := parsed.Secrets["database"].Fields["note"].Value; got != value {
		t.Fatalf("round-trip mismatch: got %q, want %q", got, value)
	}
}
