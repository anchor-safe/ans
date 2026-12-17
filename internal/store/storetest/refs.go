package storetest

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"

	"github.com/anchor-safe/ans/internal/store"
)

// RunReferences exercises the additive ReferenceStore contract.
func RunReferences(t *testing.T, open func(t *testing.T) store.ReferenceStore) {
	t.Helper()
	ctx := context.Background()

	appOne := store.AppRef{
		AppNamespace: "argocd",
		AppName:      "blackbox",
		Project:      "default",
		SourceRepo:   "https://git.example/apps.git",
		SourcePath:   "helm/blackbox",
		Refs:         []string{"payments/dev/database#password", "payments/dev/database#host"},
	}
	appTwo := store.AppRef{
		AppNamespace: "argocd",
		AppName:      "blackbox",
		Project:      "default",
		SourceRepo:   "https://git.example/apps.git",
		SourcePath:   "helm/blackbox-extra",
		Refs:         []string{"payments/dev/config#token"},
	}

	t.Run("upsert and lookups", func(t *testing.T) {
		s := open(t)
		if err := s.UpsertAppRefs(ctx, appOne); err != nil {
			t.Fatalf("upsert app one: %v", err)
		}
		if err := s.UpsertAppRefs(ctx, appTwo); err != nil {
			t.Fatalf("upsert app two: %v", err)
		}

		field, err := s.AppsForField(ctx, "payments", "dev", "database", "password")
		if err != nil {
			t.Fatalf("AppsForField: %v", err)
		}
		if got := appKeys(field); !reflect.DeepEqual(got, []string{appOne.Key()}) {
			t.Fatalf("password apps = %v", got)
		}

		secret, err := s.AppsForSecret(ctx, "payments", "dev", "database")
		if err != nil {
			t.Fatalf("AppsForSecret: %v", err)
		}
		if got := appKeys(secret); !reflect.DeepEqual(got, []string{appOne.Key()}) {
			t.Fatalf("database apps = %v", got)
		}

		env, err := s.AppsForEnv(ctx, "payments", "dev")
		if err != nil {
			t.Fatalf("AppsForEnv: %v", err)
		}
		if got := appKeys(env); !reflect.DeepEqual(got, []string{appOne.Key(), appTwo.Key()}) {
			t.Fatalf("dev apps = %v", got)
		}

		project, err := s.AppsForProject(ctx, "payments")
		if err != nil {
			t.Fatalf("AppsForProject: %v", err)
		}
		if got := appKeys(project); !reflect.DeepEqual(got, []string{appOne.Key(), appTwo.Key()}) {
			t.Fatalf("payments apps = %v", got)
		}
	})

	t.Run("replace removes old links", func(t *testing.T) {
		s := open(t)
		if err := s.UpsertAppRefs(ctx, appOne); err != nil {
			t.Fatalf("seed: %v", err)
		}
		appOne.Refs = []string{"payments/dev/database#host"}
		if err := s.UpsertAppRefs(ctx, appOne); err != nil {
			t.Fatalf("replace: %v", err)
		}
		password, err := s.AppsForField(ctx, "payments", "dev", "database", "password")
		if err != nil || len(password) != 0 {
			t.Fatalf("password apps = %v, %v", password, err)
		}
		host, err := s.AppsForField(ctx, "payments", "dev", "database", "host")
		if err != nil || len(host) != 1 {
			t.Fatalf("host apps = %v, %v", host, err)
		}
	})

	t.Run("multi-source keys stay independent", func(t *testing.T) {
		s := open(t)
		if err := s.UpsertAppRefs(ctx, appOne); err != nil {
			t.Fatalf("app one: %v", err)
		}
		if err := s.UpsertAppRefs(ctx, appTwo); err != nil {
			t.Fatalf("app two: %v", err)
		}
		list, err := s.ListAppRefs(ctx)
		if err != nil {
			t.Fatalf("ListAppRefs: %v", err)
		}
		if got := appKeys(list); !reflect.DeepEqual(got, []string{appOne.Key(), appTwo.Key()}) {
			t.Fatalf("apps = %v", got)
		}
	})

	t.Run("empty refs clear source", func(t *testing.T) {
		s := open(t)
		if err := s.UpsertAppRefs(ctx, appOne); err != nil {
			t.Fatalf("seed: %v", err)
		}
		empty := appOne
		empty.Refs = nil
		if err := s.UpsertAppRefs(ctx, empty); err != nil {
			t.Fatalf("clear: %v", err)
		}
		list, err := s.ListAppRefs(ctx)
		if err != nil || len(list) != 0 {
			t.Fatalf("apps = %v, %v", list, err)
		}
		field, err := s.AppsForField(ctx, "payments", "dev", "database", "password")
		if err != nil || len(field) != 0 {
			t.Fatalf("field = %v, %v", field, err)
		}
	})

	t.Run("delete is idempotent", func(t *testing.T) {
		s := open(t)
		if err := s.UpsertAppRefs(ctx, appOne); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := s.DeleteAppRefs(ctx, appOne.Key()); err != nil {
			t.Fatalf("delete: %v", err)
		}
		if err := s.DeleteAppRefs(ctx, appOne.Key()); err != nil {
			t.Fatalf("second delete: %v", err)
		}
		list, err := s.ListAppRefs(ctx)
		if err != nil || len(list) != 0 {
			t.Fatalf("apps = %v, %v", list, err)
		}
	})

	t.Run("normalizes duplicate refs", func(t *testing.T) {
		s := open(t)
		app := appOne
		app.Refs = []string{"payments/dev/database#password", "payments/dev/database#password"}
		if err := s.UpsertAppRefs(ctx, app); err != nil {
			t.Fatalf("upsert: %v", err)
		}
		list, err := s.ListAppRefs(ctx)
		if err != nil || len(list) != 1 {
			t.Fatalf("apps = %v, %v", list, err)
		}
		if !reflect.DeepEqual(list[0].Refs, []string{"payments/dev/database#password"}) {
			t.Fatalf("refs = %v", list[0].Refs)
		}
	})

	t.Run("invalid ref fails", func(t *testing.T) {
		s := open(t)
		app := appOne
		app.Refs = []string{"not-a-ref"}
		if err := s.UpsertAppRefs(ctx, app); !errors.Is(err, store.ErrInvalidReference) {
			t.Fatalf("error = %v, want ErrInvalidReference", err)
		}
	})

	t.Run("generic usages coexist with legacy argocd records", func(t *testing.T) {
		s := open(t)
		legacy := appOne
		usage := store.AppRef{
			Kind:           "ansible",
			AppNamespace:   legacy.AppNamespace,
			AppName:        legacy.AppName,
			Project:        legacy.Project,
			Owner:          "dba-team",
			RegisteredBy:   "ansible-token",
			SourceRepo:     legacy.SourceRepo,
			SourcePath:     legacy.SourcePath,
			SourceRevision: "main",
			Refs:           []string{"payments/dev/database#password"},
		}
		if legacy.Key() == usage.Key() {
			t.Fatal("generic usage key collided with legacy argocd key")
		}
		if err := s.UpsertAppRefs(ctx, legacy); err != nil {
			t.Fatalf("legacy upsert: %v", err)
		}
		if err := s.UpsertAppRefs(ctx, usage); err != nil {
			t.Fatalf("usage upsert: %v", err)
		}
		list, err := s.ListAppRefs(ctx)
		if err != nil {
			t.Fatalf("ListAppRefs: %v", err)
		}
		if got := appKeys(list); !reflect.DeepEqual(got, []string{usage.Key(), legacy.Key()}) {
			t.Fatalf("keys = %v", got)
		}
		var found *store.AppRef
		for i := range list {
			if list[i].Key() == usage.Key() {
				found = &list[i]
			}
		}
		if found == nil || found.EffectiveKind() != "ansible" || found.Owner != "dba-team" || found.RegisteredBy != "ansible-token" || found.SourceRevision != "main" {
			t.Fatalf("generic usage = %+v", found)
		}
		legacyApps, err := s.AppsForSecret(ctx, "payments", "dev", "database")
		if err != nil || len(legacyApps) != 2 {
			t.Fatalf("database usages = %v, %v", legacyApps, err)
		}
	})

	t.Run("generic usage validation", func(t *testing.T) {
		s := open(t)
		cases := []store.AppRef{
			{Kind: "ansible", AppName: "", AppNamespace: "prod", Refs: []string{"payments/dev/database#password"}},
			{Kind: "Bad Kind", AppName: "db", Refs: []string{"payments/dev/database#password"}},
			{Kind: "argocd", AppName: "app", AppNamespace: "", Refs: []string{"payments/dev/database#password"}},
			{Kind: "ansible", AppName: "db", Owner: "bad\nline", Refs: []string{"payments/dev/database#password"}},
		}
		for i, app := range cases {
			if err := s.UpsertAppRefs(ctx, app); !errors.Is(err, store.ErrInvalidReference) {
				t.Fatalf("case %d error = %v, want ErrInvalidReference", i, err)
			}
		}
		ok := store.AppRef{Kind: "ansible", AppName: "db", SourcePath: "playbooks/db.yml", Owner: "dba-team", Refs: []string{"payments/dev/database#password"}}
		if err := s.UpsertAppRefs(ctx, ok); err != nil {
			t.Fatalf("non-argocd usage without namespace: %v", err)
		}
	})
}

func appKeys(apps []store.AppRef) []string {
	out := make([]string, 0, len(apps))
	for _, app := range apps {
		out = append(out, app.Key())
	}
	sort.Strings(out)
	return out
}
