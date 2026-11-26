package authz

import (
	"strings"
	"testing"
)

func TestRolesAndBindings(t *testing.T) {
	identity := Identity{
		ID:       "id-1",
		Name:     "alice",
		Bindings: map[string]Role{"payments": RoleEditor, "billing": RoleViewer},
	}
	if identity.RoleFor("payments") != RoleEditor || !identity.CanEdit("payments") {
		t.Fatalf("payments bindings = %+v", identity.Bindings)
	}
	if identity.RoleFor("billing") != RoleViewer || identity.CanEdit("billing") {
		t.Fatalf("billing bindings = %+v", identity.Bindings)
	}
	if identity.CanView("other") || identity.CanEdit("other") {
		t.Fatal("unbound project must be invisible")
	}
}

func TestPrincipalDecisions(t *testing.T) {
	viewer := Principal{Identity: Identity{Bindings: map[string]Role{"payments": RoleViewer}}}
	if !viewer.CanView("payments") || viewer.CanEdit("payments") {
		t.Fatal("viewer must read but not write")
	}
	if viewer.IsAdmin() {
		t.Fatal("viewer is not admin")
	}

	editor := Principal{Identity: Identity{Bindings: map[string]Role{"payments": RoleEditor}}}
	if !editor.CanEdit("payments") || editor.IsAdmin() {
		t.Fatal("editor must write but not administer")
	}

	admin := Principal{Identity: Identity{Admin: true}}
	if !admin.CanView("anything") || !admin.CanEdit("anything") || !admin.IsAdmin() {
		t.Fatal("admin must bypass bindings")
	}

	root := RootPrincipal()
	if !root.Root || !root.IsAdmin() || !root.CanView("x") || !root.CanEdit("x") {
		t.Fatal("root must be an admin")
	}
}

func TestAuthorizerDenyByDefault(t *testing.T) {
	auth := Authorizer{}
	anonymous := Principal{}
	if auth.View(anonymous, "payments") || auth.Edit(anonymous, "payments") || auth.Admin(anonymous) {
		t.Fatal("empty principal must be denied")
	}
	if auth.View(RootPrincipal(), "") {
		t.Fatal("empty project must be denied")
	}
	if !auth.Admin(RootPrincipal()) || !auth.Edit(RootPrincipal(), "payments") {
		t.Fatal("root must be allowed")
	}
}

func TestTokens(t *testing.T) {
	secret, hash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if !strings.HasPrefix(secret, tokenPrefix) || len(secret) < 40 {
		t.Fatalf("unexpected token %q", secret)
	}
	if len(hash) != 64 || hash != HashToken(secret) {
		t.Fatalf("hash = %q", hash)
	}
	if HashToken("  "+secret+"\n") != hash {
		t.Fatal("hash must trim whitespace")
	}
	other, otherHash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if other == secret || otherHash == hash {
		t.Fatal("tokens must be unique")
	}
	if hash == secret {
		t.Fatal("hash must not equal the secret")
	}
}

func TestValidation(t *testing.T) {
	if err := ValidateName("  "); err == nil {
		t.Fatal("empty name must be rejected")
	}
	if err := ValidateName(strings.Repeat("a", 65)); err == nil {
		t.Fatal("long name must be rejected")
	}
	if err := ValidateName("alice"); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	if err := ValidateBindings(map[string]Role{"Payments": RoleViewer}); err == nil {
		t.Fatal("invalid project must be rejected")
	}
	if err := ValidateBindings(map[string]Role{"payments": "owner"}); err == nil {
		t.Fatal("invalid role must be rejected")
	}
	if err := ValidateBindings(map[string]Role{"payments": RoleEditor}); err != nil {
		t.Fatalf("valid bindings rejected: %v", err)
	}
}

func TestNewID(t *testing.T) {
	first, err := NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	second, _ := NewID()
	if len(first) != 32 || first == second {
		t.Fatalf("ids = %q %q", first, second)
	}
}
