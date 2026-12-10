package refresh

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type fakeRefresher struct {
	mu      sync.Mutex
	calls   []store.AppRef
	results []error
	next    int
}

func (f *fakeRefresher) Refresh(_ context.Context, app store.AppRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, app)
	var err error
	if f.next < len(f.results) {
		err = f.results[f.next]
	}
	f.next++
	return err
}

func (f *fakeRefresher) apps() []store.AppRef {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.AppRef(nil), f.calls...)
}

func testApp(name, path, ref string) store.AppRef {
	return store.AppRef{
		AppNamespace: "argocd",
		AppName:      name,
		Project:      "default",
		SourceRepo:   "https://git.example/apps.git",
		SourcePath:   path,
		Refs:         []string{ref},
	}
}

func testCoordinator(t *testing.T, st *storetest.Memory, argo *fakeRefresher, debounce time.Duration) *Coordinator {
	t.Helper()
	c := New(Options{
		Store:                 st,
		Argo:                  argo,
		Audit:                 st,
		Debounce:              debounce,
		Concurrency:           2,
		Timeout:               time.Second,
		Retries:               0,
		ReconcileInterval:     time.Millisecond,
		DisableReconciliation: true,
		Logger:                slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return c
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(string(p))
	return len(p), nil
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func TestCoordinatorRefreshesOnlyAffected(t *testing.T) {
	st := storetest.NewMemory()
	argo := &fakeRefresher{}
	c := testCoordinator(t, st, argo, 10*time.Millisecond)
	c.Start(context.Background())
	defer c.Close()

	password := testApp("blackbox", "helm/blackbox", "payments/dev/database#password")
	host := testApp("blackbox-extra", "helm/extra", "payments/dev/database#host")
	if err := st.UpsertAppRefs(context.Background(), password); err != nil {
		t.Fatalf("upsert password: %v", err)
	}
	if err := st.UpsertAppRefs(context.Background(), host); err != nil {
		t.Fatalf("upsert host: %v", err)
	}

	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password", Actor: "alice"})
	waitFor(t, func() bool { return len(argo.apps()) == 1 })
	apps := argo.apps()
	if len(apps) != 1 || apps[0].Key() != password.Key() {
		t.Fatalf("refreshed apps = %+v", apps)
	}

	var records []audit.Record
	waitFor(t, func() bool {
		result, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_refresh"})
		if err != nil {
			return false
		}
		records = result.Records
		return len(records) == 1
	})
	if records[0].Application != "blackbox" || records[0].AppNamespace != "argocd" || records[0].Decision != "allow" {
		t.Fatalf("audit = %+v", records[0])
	}
}

func TestCoordinatorDebouncesRepeatedChanges(t *testing.T) {
	st := storetest.NewMemory()
	argo := &fakeRefresher{}
	c := testCoordinator(t, st, argo, 50*time.Millisecond)
	c.Start(context.Background())
	defer c.Close()
	if err := st.UpsertAppRefs(context.Background(), testApp("blackbox", "helm/blackbox", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
	time.Sleep(150 * time.Millisecond)
	if got := len(argo.apps()); got != 1 {
		t.Fatalf("refresh calls = %d, want 1", got)
	}
}

func TestCoordinatorRemovesMissingApplication(t *testing.T) {
	st := storetest.NewMemory()
	argo := &fakeRefresher{results: []error{&StatusError{Status: http.StatusNotFound}}}
	c := testCoordinator(t, st, argo, 10*time.Millisecond)
	c.Start(context.Background())
	defer c.Close()
	if err := st.UpsertAppRefs(context.Background(), testApp("missing", "helm/missing", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
	waitFor(t, func() bool {
		apps, err := st.ListAppRefs(context.Background())
		return err == nil && len(apps) == 0
	})
	waitFor(t, func() bool {
		result, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_refresh"})
		return err == nil && len(result.Records) == 1 && result.Records[0].Decision == "error"
	})
}

func TestCoordinatorStartupReconciliation(t *testing.T) {
	st := storetest.NewMemory()
	if err := st.UpsertAppRefs(context.Background(), testApp("existing", "helm/existing", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	argo := &fakeRefresher{}
	c := testCoordinator(t, st, argo, 10*time.Millisecond)
	c.opts.DisableReconciliation = false
	c.Start(context.Background())
	defer c.Close()
	waitFor(t, func() bool { return len(argo.apps()) == 1 })
	if got := argo.apps()[0].AppName; got != "existing" {
		t.Fatalf("reconciled app = %q", got)
	}
}

func TestCoordinatorReconciliationWaitsForLeader(t *testing.T) {
	st := storetest.NewMemory()
	if err := st.UpsertAppRefs(context.Background(), testApp("waiting", "helm/waiting", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	var leader atomic.Bool
	argo := &fakeRefresher{}
	c := testCoordinator(t, st, argo, 10*time.Millisecond)
	c.opts.DisableReconciliation = false
	c.opts.LeaderCheck = leader.Load
	c.Start(context.Background())
	defer c.Close()

	time.Sleep(100 * time.Millisecond)
	if got := len(argo.apps()); got != 0 {
		t.Fatalf("follower refreshed %d apps", got)
	}
	leader.Store(true)
	waitFor(t, func() bool { return len(argo.apps()) == 1 })
}

func TestCoordinatorReconcilesAfterLeadershipRegain(t *testing.T) {
	st := storetest.NewMemory()
	if err := st.UpsertAppRefs(context.Background(), testApp("regain", "helm/regain", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	var leader atomic.Bool
	leader.Store(true)
	argo := &fakeRefresher{}
	c := testCoordinator(t, st, argo, 10*time.Millisecond)
	c.leaderPoll = 5 * time.Millisecond
	c.opts.DisableReconciliation = false
	c.opts.LeaderCheck = leader.Load
	c.Start(context.Background())
	defer c.Close()

	waitFor(t, func() bool { return len(argo.apps()) == 1 })
	leader.Store(false)
	time.Sleep(50 * time.Millisecond)
	leader.Store(true)
	waitFor(t, func() bool { return len(argo.apps()) == 2 })
}

func TestCoordinatorSkipsRefreshWhileFollower(t *testing.T) {
	st := storetest.NewMemory()
	if err := st.UpsertAppRefs(context.Background(), testApp("follower", "helm/follower", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	var leader atomic.Bool
	argo := &fakeRefresher{}
	c := testCoordinator(t, st, argo, 10*time.Millisecond)
	c.opts.LeaderCheck = leader.Load
	c.Start(context.Background())
	defer c.Close()
	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
	time.Sleep(200 * time.Millisecond)
	if got := len(argo.apps()); got != 0 {
		t.Fatalf("follower refreshed %d apps", got)
	}
}

func TestArgoClientRefreshConditionError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":{"conditions":[{"type":"ComparisonError","message":"template failed"}]}}`))
	}))
	defer srv.Close()

	client := NewArgoClient(srv.URL, "token", "argocd", srv.Client())
	err := client.Refresh(context.Background(), store.AppRef{AppName: "broken"})
	var appErr *RefreshError
	if !errors.As(err, &appErr) || appErr.Message != "template failed" {
		t.Fatalf("error = %v", err)
	}
}

func TestArgoClientRefresh(t *testing.T) {
	var path, query, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query, auth = r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewArgoClient(srv.URL, "argo-token", "argocd", srv.Client())
	app := store.AppRef{AppName: "blackbox", AppNamespace: "argocd"}
	if err := client.Refresh(context.Background(), app); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if path != "/api/v1/applications/blackbox" || auth != "Bearer argo-token" {
		t.Fatalf("path = %q, auth = %q", path, auth)
	}
	if query != "appNamespace=argocd&refresh=hard" {
		t.Fatalf("query = %q", query)
	}
}

func TestArgoClientStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := NewArgoClient(srv.URL, "token", "argocd", srv.Client())
	err := client.Refresh(context.Background(), store.AppRef{AppName: "missing"})
	var status *StatusError
	if !errors.As(err, &status) || status.Status != http.StatusNotFound {
		t.Fatalf("error = %v", err)
	}
}

func TestCoordinatorRetriesServerErrors(t *testing.T) {
	st := storetest.NewMemory()
	argo := &fakeRefresher{results: []error{&StatusError{Status: http.StatusInternalServerError}, nil}}
	c := testCoordinator(t, st, argo, 10*time.Millisecond)
	c.opts.Retries = 1
	c.Start(context.Background())
	defer c.Close()
	if err := st.UpsertAppRefs(context.Background(), testApp("retry", "helm/retry", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
	waitFor(t, func() bool { return len(argo.apps()) == 2 })
	if len(argo.apps()) != 2 {
		t.Fatalf("calls = %d", len(argo.apps()))
	}
}

func TestCoordinatorEnqueueBeforeStartIsIgnored(t *testing.T) {
	c := New(Options{Store: storetest.NewMemory(), Argo: &fakeRefresher{}})
	c.Enqueue(Change{Kind: KindFieldSet})
	c.Close()
}
