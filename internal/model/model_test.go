package model

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidNames(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{"project simple", "payments", true},
		{"project with dot and dash", "pay-ments.v2", true},
		{"project leading dash", "-payments", false},
		{"project uppercase", "Payments", false},
		{"project too long", strings.Repeat("a", 64), false},
		{"project slash", "pay/ments", false},
		{"field simple", "db-password", true},
		{"field with dot and underscore", "db.pass_word", true},
		{"field empty", "", false},
		{"field uppercase", "DB_PASSWORD", false},
		{"field hash", "db#password", false},
		{"field space", "db password", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidProject(tt.value); got != tt.valid && strings.Contains(tt.name, "project") {
				t.Fatalf("ValidProject(%q) = %v, want %v", tt.value, got, tt.valid)
			}
			if got := ValidField(tt.value); got != tt.valid && strings.Contains(tt.name, "field") {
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

func TestDocumentRoundTripAndValidate(t *testing.T) {
	doc := NewDocument("payments")
	doc.Revision = 4
	doc.Fields["db-password"] = FieldEntry{Value: "s3cr3t", UpdatedAt: time.Unix(0, 0).UTC()}

	b, err := doc.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	parsed, err := ParseDocument(b)
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	if err := parsed.Validate("payments", 4); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if parsed.Fields["db-password"].Value != "s3cr3t" {
		t.Fatalf("value lost in round-trip: %+v", parsed.Fields)
	}
}

func TestDocumentValidateRejectsMismatch(t *testing.T) {
	doc := NewDocument("payments")
	doc.Revision = 2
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

	withBadField := NewDocument("payments")
	withBadField.Fields["empty"] = FieldEntry{}
	if err := withBadField.Validate("payments", 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("empty field value: got %v, want ErrCorrupt", err)
	}
}

func TestDocumentSizeLimit(t *testing.T) {
	doc := NewDocument("payments")
	doc.Fields["big"] = FieldEntry{Value: strings.Repeat("x", MaxDocumentBytes+1)}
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
	doc.Fields["note"] = FieldEntry{Value: value}

	raw, err := doc.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	parsed, err := ParseDocument(raw)
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	if got := parsed.Fields["note"].Value; got != value {
		t.Fatalf("round-trip mismatch: got %q, want %q", got, value)
	}
}
