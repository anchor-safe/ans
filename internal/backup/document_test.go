package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

func validDocument() Document {
	return Document{
		Schema: Schema,
		Meta:   Meta{StoreID: "store-1", ClusterID: "cluster-1", SchemaVersion: Schema},
		Projects: map[string]model.Record{
			"payments": {V: 1, Alg: "TINK_AES256_GCM", Revision: 2, Ciphertext: []byte("cipher-index")},
		},
		Secrets: map[string]model.Record{
			"payments/id-1": {V: 1, Alg: "TINK_AES256_GCM", Revision: 1, Ciphertext: []byte("cipher-secret")},
		},
		Identities: map[string]authz.Identity{
			"id-1": {
				ID:        "id-1",
				Name:      "alice",
				TokenHash: "hash-1",
				CreatedAt: time.Unix(1, 0).UTC(),
			},
		},
		Users: map[string]authn.User{
			"user-1": {
				ID: "user-1", Username: "alice", IdentityID: "id-1",
				PasswordHash: "hash", CreatedAt: time.Unix(1, 0).UTC(),
			},
		},
		Audit: []audit.Record{{
			ID: 1,
			Event: audit.Event{
				Time:     time.Unix(1_700_000_000, 0).UTC().Format(time.RFC3339Nano),
				Op:       "reveal",
				Caller:   "alice",
				Decision: "allow",
			},
		}},
		Refs: []store.AppRef{{
			AppNamespace: "argocd",
			AppName:      "blackbox",
			Project:      "default",
			SourceRepo:   "https://git.example/apps.git",
			SourcePath:   "helm/blackbox",
			Refs:         []string{"payments/dev/database#password"},
		}},
	}
}

func TestDocumentValidate(t *testing.T) {
	if err := validDocument().Validate(); err != nil {
		t.Fatalf("valid document rejected: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*Document)
	}{
		{"schema", func(d *Document) { d.Schema = 2 }},
		{"meta schema", func(d *Document) { d.Meta.SchemaVersion = 2 }},
		{"store id", func(d *Document) { d.Meta.StoreID = "" }},
		{"nil projects", func(d *Document) { d.Projects = nil }},
		{"nil secrets", func(d *Document) { d.Secrets = nil }},
		{"empty project", func(d *Document) { d.Projects[""] = model.Record{} }},
		{"secret key", func(d *Document) { d.Secrets["bad"] = model.Record{} }},
		{"identity key", func(d *Document) { d.Identities["other"] = authz.Identity{ID: "id-1", TokenHash: "hash"} }},
		{"identity hash", func(d *Document) { d.Identities["id-1"] = authz.Identity{ID: "id-1"} }},
		{"user key", func(d *Document) {
			d.Users["other"] = authn.User{ID: "user-1", Username: "alice", IdentityID: "id-1", PasswordHash: "hash"}
		}},
		{"user hash", func(d *Document) { d.Users["user-1"] = authn.User{ID: "user-1", Username: "alice", IdentityID: "id-1"} }},
		{"audit id", func(d *Document) { d.Audit[0].ID = 0 }},
		{"audit order", func(d *Document) { d.Audit = append(d.Audit, d.Audit[0]) }},
		{"audit incomplete", func(d *Document) { d.Audit[0].Op = "" }},
		{"app name", func(d *Document) { d.Refs[0].AppName = "" }},
		{"app ref", func(d *Document) { d.Refs[0].Refs = []string{"not-a-ref"} }},
		{"empty app refs", func(d *Document) { d.Refs[0].Refs = nil }},
		{"duplicate app refs", func(d *Document) { d.Refs = append(d.Refs, d.Refs[0]) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := validDocument()
			tt.mutate(&doc)
			if err := doc.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestManifestValidate(t *testing.T) {
	digest := hex.EncodeToString(make([]byte, sha256.Size))
	manifest := Manifest{
		FormatVersion: FormatVersion,
		SchemaVersion: Schema,
		AppVersion:    "dev",
		CreatedAt:     time.Unix(1, 0).UTC(),
		StoreID:       "store-1",
		ObjectKey:     "prefix/object.json.gz",
		Size:          10,
		SHA256:        digest,
		Compression:   Compression,
		KeySHA256:     digest,
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	for name, mutate := range map[string]func(*Manifest){
		"format":      func(m *Manifest) { m.FormatVersion = 2 },
		"schema":      func(m *Manifest) { m.SchemaVersion = 2 },
		"created":     func(m *Manifest) { m.CreatedAt = time.Time{} },
		"store":       func(m *Manifest) { m.StoreID = "" },
		"object":      func(m *Manifest) { m.ObjectKey = "" },
		"size":        func(m *Manifest) { m.Size = 0 },
		"sha":         func(m *Manifest) { m.SHA256 = "abc" },
		"key sha":     func(m *Manifest) { m.KeySHA256 = "abc" },
		"compression": func(m *Manifest) { m.Compression = "zip" },
	} {
		t.Run(name, func(t *testing.T) {
			copy := manifest
			mutate(&copy)
			if err := copy.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestKeyFingerprint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.key")
	raw := []byte(`{"primary_key_id":1,"key":[]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	want := sha256.Sum256(raw)
	got, err := KeyFingerprint(path)
	if err != nil {
		t.Fatalf("KeyFingerprint: %v", err)
	}
	if got != hex.EncodeToString(want[:]) {
		t.Fatalf("fingerprint = %q", got)
	}
	if _, err := KeyFingerprint(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing key must fail")
	}
}
