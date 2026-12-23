package model

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidNamesAndIDs(t *testing.T) {
	projectTests := []struct {
		name  string
		value string
		valid bool
	}{
		{"simple", "payments", true},
		{"dot and dash", "pay-ments.v2", true},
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
		{"dot and underscore", "db.pass_word", true},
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
	}

	fieldTests := []struct {
		name  string
		value string
		valid bool
	}{
		{"simple", "db-password", true},
		{"dot and underscore", "db.pass_word", true},
		{"camelCase", "appType", true},
		{"uppercase start", "ApiKey", true},
		{"leading separator", "-bad", false},
		{"empty", "", false},
		{"hash", "db#password", false},
		{"slash", "db/password", false},
		{"space", "db password", false},
	}
	for _, tt := range fieldTests {
		t.Run("field "+tt.name, func(t *testing.T) {
			if got := ValidField(tt.value); got != tt.valid {
				t.Fatalf("ValidField(%q) = %v, want %v", tt.value, got, tt.valid)
			}
		})
	}

	if !ValidSecretID("0123456789abcdef0123456789abcdef") {
		t.Fatal("valid 32-hex secret id rejected")
	}
	for _, id := range []string{"", "abc", strings.ToUpper("0123456789abcdef0123456789abcdef"), "0123456789abcdef0123456789abcde/"} {
		if ValidSecretID(id) {
			t.Fatalf("invalid secret id %q accepted", id)
		}
	}
}

func TestAADIsTypedAndStable(t *testing.T) {
	index := string(AADIndex("store-1", "payments", 3))
	if index != "ans:v1|store-1|project|payments|index|3" {
		t.Fatalf("index AAD = %q", index)
	}
	secret := string(AADSecret("store-1", "payments", "dev", "abc", 2))
	if secret != "ans:v1|store-1|project|payments|env|dev|secret|abc|2" {
		t.Fatalf("secret AAD = %q", secret)
	}
	if index == secret {
		t.Fatal("index and secret AAD must differ")
	}
	if string(AADSecret("store-1", "payments", "dev", "def", 2)) == secret {
		t.Fatal("AAD must change with the secret id")
	}
	if string(AADSecret("store-2", "payments", "dev", "abc", 2)) == secret {
		t.Fatal("AAD must change with the store")
	}
	if string(AADSecret("store-1", "other", "dev", "abc", 2)) == secret {
		t.Fatal("AAD must change with the project")
	}
	if string(AADSecret("store-1", "payments", "dev", "abc", 3)) == secret {
		t.Fatal("AAD must change with the revision")
	}
}

func TestNewSecretID(t *testing.T) {
	first, err := NewSecretID()
	if err != nil {
		t.Fatalf("NewSecretID: %v", err)
	}
	second, err := NewSecretID()
	if err != nil {
		t.Fatalf("NewSecretID: %v", err)
	}
	if len(first) != 32 || !ValidSecretID(first) || first == second {
		t.Fatalf("ids = %q %q", first, second)
	}
}

func TestIndexRoundTripAndValidate(t *testing.T) {
	id, _ := NewSecretID()
	index := NewIndex("payments")
	index.Revision = 4
	env := NewEnvMeta("", time.Unix(1, 0))
	env.Secrets["database"] = SecretMeta{
		ID:        id,
		Revision:  3,
		UpdatedAt: time.Unix(1, 0).UTC(),
		Fields:    []string{"host", "password"},
	}
	index.Envs["dev"] = env

	b, err := index.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	if _, ok := raw["fields"]; ok {
		t.Fatalf("index contains a top-level fields value: %s", b)
	}
	envs := raw["envs"].(map[string]any)
	secrets := envs["dev"].(map[string]any)["secrets"].(map[string]any)
	database := secrets["database"].(map[string]any)
	if database["id"] != id {
		t.Fatalf("id lost: %v", database)
	}
	if _, ok := database["value"]; ok {
		t.Fatalf("index contains a value: %v", database)
	}

	parsed, err := ParseIndex(b)
	if err != nil {
		t.Fatalf("ParseIndex: %v", err)
	}
	if err := parsed.Validate("payments", 4); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if parsed.Envs["dev"].Secrets["database"].Fields[1] != "password" {
		t.Fatalf("fields lost: %+v", parsed.Envs["dev"].Secrets["database"].Fields)
	}
}

func TestIndexValidateRejectsMismatch(t *testing.T) {
	id, _ := NewSecretID()
	base := NewIndex("payments")
	base.Revision = 2
	env := NewEnvMeta("", time.Unix(1, 0))
	env.Secrets["database"] = SecretMeta{ID: id, Revision: 1, Fields: []string{}}
	base.Envs["dev"] = env

	if err := base.Validate("other", 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("wrong project: %v", err)
	}
	if err := base.Validate("payments", 3); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("wrong revision: %v", err)
	}
	old := base
	old.Schema = 3
	if err := old.Validate("payments", 2); !errors.Is(err, ErrSchemaUnsupported) {
		t.Fatalf("schema 3: %v", err)
	}

	badName := base
	badName.Envs = map[string]EnvMeta{"dev": {Secrets: map[string]SecretMeta{"bad/name": {ID: id, Revision: 1}}}}
	if err := badName.Validate("payments", 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("bad secret name: %v", err)
	}
	badID := base
	badID.Envs = map[string]EnvMeta{"dev": {Secrets: map[string]SecretMeta{"database": {ID: "short", Revision: 1}}}}
	if err := badID.Validate("payments", 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("bad id: %v", err)
	}
	duplicateID := base
	duplicateID.Envs = map[string]EnvMeta{"dev": {Secrets: map[string]SecretMeta{
		"one": {ID: id, Revision: 1},
		"two": {ID: id, Revision: 1},
	}}}
	if err := duplicateID.Validate("payments", 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("duplicate id: %v", err)
	}
	badRevision := base
	badRevision.Envs = map[string]EnvMeta{"dev": {Secrets: map[string]SecretMeta{"database": {ID: id, Revision: 3}}}}
	if err := badRevision.Validate("payments", 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("secret revision: %v", err)
	}
	unsorted := base
	unsorted.Envs = map[string]EnvMeta{"dev": {Secrets: map[string]SecretMeta{"database": {ID: id, Revision: 1, Fields: []string{"z", "a"}}}}}
	if err := unsorted.Validate("payments", 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("unsorted fields: %v", err)
	}
	duplicateField := base
	duplicateField.Envs = map[string]EnvMeta{"dev": {Secrets: map[string]SecretMeta{"database": {ID: id, Revision: 1, Fields: []string{"a", "a"}}}}}
	if err := duplicateField.Validate("payments", 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("duplicate field: %v", err)
	}
}

func TestSecretDocumentRoundTripAndValidate(t *testing.T) {
	id, _ := NewSecretID()
	doc := NewSecretDocument("payments", "dev", id, time.Unix(0, 0))
	doc.Revision = 2
	doc.Fields["password"] = FieldEntry{Value: "s3cr3t", UpdatedAt: time.Unix(0, 0).UTC()}
	doc.Fields["user"] = FieldEntry{Value: "app", UpdatedAt: time.Unix(0, 0).UTC()}

	b, err := doc.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	parsed, err := ParseSecretDocument(b)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := parsed.Validate("payments", "dev", id, 2); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if parsed.Fields["password"].Value != "s3cr3t" {
		t.Fatalf("value lost: %+v", parsed.Fields)
	}
}

func TestSecretDocumentValidateRejectsMismatch(t *testing.T) {
	id, _ := NewSecretID()
	doc := NewSecretDocument("payments", "dev", id, time.Unix(0, 0))
	if err := doc.Validate("other", "dev", id, 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("wrong project: %v", err)
	}
	if err := doc.Validate("payments", "other", id, 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("wrong env: %v", err)
	}
	if err := doc.Validate("payments", "dev", "other", 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("wrong id: %v", err)
	}
	if err := doc.Validate("payments", "dev", id, 2); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("wrong revision: %v", err)
	}
	old := doc
	old.Schema = 3
	if err := old.Validate("payments", "dev", id, 1); !errors.Is(err, ErrSchemaUnsupported) {
		t.Fatalf("schema 3: %v", err)
	}
	doc.Fields["empty"] = FieldEntry{}
	if err := doc.Validate("payments", "dev", id, 1); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("empty value: %v", err)
	}
}

func TestDocumentSizeLimits(t *testing.T) {
	index := NewIndex("payments")
	env := NewEnvMeta("", time.Unix(1, 0))
	env.Secrets["huge"] = SecretMeta{ID: strings.Repeat("b", 32), Revision: 1, Fields: []string{strings.Repeat("f", MaxDocumentBytes)}}
	index.Envs["dev"] = env
	if _, err := index.Marshal(); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("index size: got %v", err)
	}

	doc := NewSecretDocument("payments", "dev", strings.Repeat("a", 32), time.Unix(0, 0))
	doc.Fields["big"] = FieldEntry{Value: strings.Repeat("x", MaxDocumentBytes+1)}
	if _, err := doc.Marshal(); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("secret size: got %v", err)
	}
}

func TestParseCorrupt(t *testing.T) {
	if _, err := ParseIndex([]byte("{not json")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("index: got %v", err)
	}
	if _, err := ParseSecretDocument([]byte("{not json")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("secret: got %v", err)
	}
}

func TestSecretDocumentPreservesArbitraryText(t *testing.T) {
	value := "line1\nline2|quote\"end é🔐"
	id, _ := NewSecretID()
	doc := NewSecretDocument("payments", "dev", id, time.Unix(0, 0))
	doc.Fields["note"] = FieldEntry{Value: value}
	raw, err := doc.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	parsed, err := ParseSecretDocument(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := parsed.Fields["note"].Value; got != value {
		t.Fatalf("round-trip mismatch: got %q, want %q", got, value)
	}
}

func TestMetadataValidationAndFallback(t *testing.T) {
	if got := DisplayNameOrSlug("", "database"); got != "database" {
		t.Fatalf("fallback = %q", got)
	}
	if got := DisplayNameOrSlug("База данных", "database"); got != "База данных" {
		t.Fatalf("display name = %q", got)
	}
	if !ValidDisplayName("") || !ValidDisplayName("База данных 🚀") {
		t.Fatal("valid display names rejected")
	}
	if ValidDisplayName("line\nbreak") || ValidDisplayName(strings.Repeat("я", MaxDisplayNameRunes+1)) {
		t.Fatal("invalid display names accepted")
	}
	if !ValidDescription(strings.Repeat("x", MaxDescriptionBytes)) || ValidDescription(strings.Repeat("x", MaxDescriptionBytes+1)) {
		t.Fatal("description limit mismatch")
	}
	tags, err := NormalizeTags([]string{" prod ", "db", "prod"})
	if err != nil || len(tags) != 2 || tags[0] != "db" || tags[1] != "prod" {
		t.Fatalf("tags = %v, %v", tags, err)
	}
	if _, err := NormalizeTags([]string{"bad\ntag"}); err == nil {
		t.Fatal("control character tag accepted")
	}
	if !ValidTags([]string{"a"}) || ValidTags([]string{"a", "a"}) || ValidTags(make([]string, MaxTags+1)) {
		t.Fatal("tag validation mismatch")
	}
}

func TestLegacyIndexWithoutMetadataAndNewFieldsRoundTrip(t *testing.T) {
	legacy := `{"schema":4,"project":"payments","revision":1,"envs":{"dev":{"created_at":"2026-01-01T00:00:00Z","secrets":{"database":{"id":"0123456789abcdef0123456789abcdef","revision":1,"updated_at":"2026-01-01T00:00:00Z","fields":["a"]}}}}}`
	parsed, err := ParseIndex([]byte(legacy))
	if err != nil {
		t.Fatalf("parse legacy: %v", err)
	}
	if err := parsed.Validate("payments", 1); err != nil {
		t.Fatalf("legacy index invalid: %v", err)
	}
	meta := parsed.Envs["dev"].Secrets["database"]
	if DisplayNameOrSlug(meta.DisplayName, "database") != "database" || meta.Description != "" || meta.Tags != nil {
		t.Fatalf("legacy metadata = %+v", meta)
	}
	parsed.DisplayName = "Payments"
	parsed.Tags = []string{"prod"}
	env := parsed.Envs["dev"]
	env.DisplayName = "Development"
	env.Owner = "ops"
	parsed.Envs["dev"] = env
	meta.DisplayName = "Database"
	meta.Owner = "dba"
	parsed.Envs["dev"].Secrets["database"] = meta
	raw, err := parsed.Marshal()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	again, err := ParseIndex(raw)
	if err != nil || again.DisplayName != "Payments" || again.Envs["dev"].DisplayName != "Development" || again.Envs["dev"].Secrets["database"].Owner != "dba" {
		t.Fatalf("round trip = %+v, %v", again, err)
	}
}
