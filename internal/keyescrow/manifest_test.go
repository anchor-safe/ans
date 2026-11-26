package keyescrow

import (
	"strings"
	"testing"
	"time"
)

func validManifest() Manifest {
	return Manifest{
		FormatVersion: FormatVersion,
		AgeFormat:     AgeFormat,
		CreatedAt:     time.Unix(1, 0).UTC(),
		StoreID:       "store-1",
		Recipient:     "age1test",
		ObjectKey:     "escrow/store-1/master.key.age",
		Size:          10,
		SHA256:        strings.Repeat("a", 64),
		KeySHA256:     strings.Repeat("b", 64),
	}
}

func TestManifestValidate(t *testing.T) {
	manifest := validManifest()
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	if _, err := manifest.Bytes(); err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	for name, mutate := range map[string]func(*Manifest){
		"format":    func(m *Manifest) { m.FormatVersion = 2 },
		"age":       func(m *Manifest) { m.AgeFormat = "pgp" },
		"created":   func(m *Manifest) { m.CreatedAt = time.Time{} },
		"store":     func(m *Manifest) { m.StoreID = "" },
		"recipient": func(m *Manifest) { m.Recipient = "" },
		"object":    func(m *Manifest) { m.ObjectKey = "/bad" },
		"size":      func(m *Manifest) { m.Size = 0 },
		"sha":       func(m *Manifest) { m.SHA256 = "x" },
		"key sha":   func(m *Manifest) { m.KeySHA256 = "x" },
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

func TestObjectKeys(t *testing.T) {
	if got := ObjectKey("escrow", "store-1"); got != "escrow/store-1/master.key.age" {
		t.Fatalf("ObjectKey = %q", got)
	}
	if got := ManifestKey("escrow", "store-1"); got != "escrow/store-1/master.key.manifest.json" {
		t.Fatalf("ManifestKey = %q", got)
	}
	if got := ObjectKey("", "store-1"); got != "store-1/master.key.age" {
		t.Fatalf("empty prefix = %q", got)
	}
}
