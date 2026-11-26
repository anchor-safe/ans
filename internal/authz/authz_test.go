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

func TestSecretScopes(t *testing.T) {
	viewer := Identity{Bindings: map[string]Role{
		"payments/database": RoleViewer,
		"billing":           RoleViewer,
	}}
	if !viewer.CanView("payments") {
		t.Fatal("a secret binding must make the project visible")
	}
	if viewer.CanEdit("payments") {
		t.Fatal("a secret binding must not grant project edit")
	}
	if !viewer.CanViewSecret("payments", "database") || viewer.CanEditSecret("payments", "database") {
		t.Fatal("secret viewer must read but not write its secret")
	}
	if viewer.CanViewSecret("payments", "api") {
		t.Fatal("a sibling secret must stay invisible")
	}

	secretEditor := Identity{Bindings: map[string]Role{"payments/database": RoleEditor}}
	if !secretEditor.CanEditSecret("payments", "database") || secretEditor.CanEdit("payments") {
		t.Fatal("secret editor must write only its secret")
	}

	additive := Identity{Bindings: map[string]Role{
		"payments":          RoleViewer,
		"payments/database": RoleEditor,
	}}
	if strongest := additive.RoleForSecret("payments", "database"); strongest != RoleEditor {
		t.Fatalf("secret editor must win over project viewer: %q", strongest)
	}
	if !additive.CanEditSecret("payments", "database") {
		t.Fatal("additive roles must allow the secret editor")
	}

	projectEditor := Identity{Bindings: map[string]Role{
		"payments":          RoleEditor,
		"payments/database": RoleViewer,
	}}
	if projectEditor.RoleForSecret("payments", "database") != RoleEditor {
		t.Fatal("a secret viewer must not downgrade a project editor")
	}
	if !projectEditor.CanEditSecret("payments", "api") {
		t.Fatal("project editor must edit sibling secrets")
	}
}

func TestDefaultViewer(t *testing.T) {
	viewer := Identity{DefaultViewer: true}
	if viewer.RoleFor("anything") != RoleViewer || !viewer.CanView("anything") {
		t.Fatal("a default viewer must read every project")
	}
	if !viewer.CanViewSecret("payments", "database") {
		t.Fatal("a default viewer must read every secret")
	}
	if viewer.CanEdit("payments") || viewer.CanEditSecret("payments", "database") {
		t.Fatal("a default viewer must not write")
	}

	projectEditor := Identity{DefaultViewer: true, Bindings: map[string]Role{"payments": RoleEditor}}
	if projectEditor.RoleFor("payments") != RoleEditor || !projectEditor.CanEdit("payments") {
		t.Fatal("a project editor binding must override the viewer baseline")
	}
	if projectEditor.RoleFor("billing") != RoleViewer || projectEditor.CanEdit("billing") {
		t.Fatal("the viewer baseline must remain on other projects")
	}

	secretEditor := Identity{DefaultViewer: true, Bindings: map[string]Role{"payments/database": RoleEditor}}
	if secretEditor.CanEdit("payments") {
		t.Fatal("a secret editor must not grant project edit")
	}
	if !secretEditor.CanEditSecret("payments", "database") {
		t.Fatal("a secret editor must write its secret")
	}
	if secretEditor.CanEditSecret("payments", "api") {
		t.Fatal("the viewer baseline must not write sibling secrets")
	}

	admin := Principal{Identity: Identity{Admin: true, DefaultViewer: true}}
	if !admin.CanEdit("anything") || !admin.IsAdmin() {
		t.Fatal("admin must stay editor everywhere")
	}

	denied := Identity{}
	if denied.CanView("payments") || denied.CanViewSecret("payments", "database") {
		t.Fatal("an identity without the flag stays deny-by-default")
	}
}

func TestParseScope(t *testing.T) {
	tests := []struct {
		scope   string
		project string
		secret  string
		ok      bool
	}{
		{"payments", "payments", "", true},
		{"payments/database", "payments", "database", true},
		{"payments/db.v2", "payments", "db.v2", true},
		{"payments/db/extra", "", "", false},
		{"payments/", "", "", false},
		{"/database", "", "", false},
		{"Payments/database", "", "", false},
		{"payments/DB", "", "", false},
		{"", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.scope, func(t *testing.T) {
			project, secret, ok := ParseScope(tt.scope)
			if ok != tt.ok || project != tt.project || secret != tt.secret {
				t.Fatalf("ParseScope(%q) = (%q, %q, %v), want (%q, %q, %v)", tt.scope, project, secret, ok, tt.project, tt.secret, tt.ok)
			}
		})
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
	if err := ValidateBindings(map[string]Role{"payments/database": RoleViewer}); err != nil {
		t.Fatalf("valid secret binding rejected: %v", err)
	}
	if err := ValidateBindings(map[string]Role{"payments/database": "owner"}); err == nil {
		t.Fatal("invalid secret role must be rejected")
	}
	if err := ValidateBindings(map[string]Role{"payments/db/extra": RoleViewer}); err == nil {
		t.Fatal("invalid scope must be rejected")
	}
	if err := ValidateBindings(map[string]Role{"payments/": RoleViewer}); err == nil {
		t.Fatal("empty secret segment must be rejected")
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
