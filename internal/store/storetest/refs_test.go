package storetest

import (
	"errors"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/store"
)

func TestMemoryReferences(t *testing.T) {
	RunReferences(t, func(*testing.T) store.ReferenceStore { return NewMemory() })
}

func TestAppRefValidate(t *testing.T) {
	valid := store.AppRef{
		AppNamespace: "argocd",
		AppName:      "blackbox",
		Project:      "default",
		SourceRepo:   "https://git.example/apps.git",
		SourcePath:   "helm/blackbox",
		Refs:         []string{"payments/dev/database#password"},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid: %v", err)
	}
	control := valid
	control.SourceRepo = "https://git.example/\x00apps.git"
	if err := control.Validate(); !errors.Is(err, store.ErrInvalidReference) {
		t.Fatalf("control: %v", err)
	}
	overlong := valid
	overlong.SourceRepo = "https://git.example/" + strings.Repeat("a", 2048)
	if err := overlong.Validate(); !errors.Is(err, store.ErrInvalidReference) {
		t.Fatalf("overlong: %v", err)
	}
	missing := valid
	missing.AppName = ""
	if err := missing.Validate(); !errors.Is(err, store.ErrInvalidReference) {
		t.Fatalf("missing name: %v", err)
	}
}
