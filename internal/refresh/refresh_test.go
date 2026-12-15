package refresh

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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

type fakeSyncer struct {
	mu             sync.Mutex
	order          []string
	refreshResults []error
	syncResults    []error
	refreshNext    int
	syncNext       int
}

func (f *fakeSyncer) Refresh(_ context.Context, _ store.AppRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "refresh")
	var err error
	if f.refreshNext < len(f.refreshResults) {
		err = f.refreshResults[f.refreshNext]
	}
	f.refreshNext++
	return err
}

func (f *fakeSyncer) Sync(_ context.Context, _ store.AppRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "sync")
	var err error
	if f.syncNext < len(f.syncResults) {
		err = f.syncResults[f.syncNext]
	}
	f.syncNext++
	return err
}

func (f *fakeSyncer) calls() (refresh, syncCount int, order []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, item := range f.order {
		if item == "refresh" {
			refresh++
		} else if item == "sync" {
			syncCount++
		}
	}
	return refresh, syncCount, append([]string(nil), f.order...)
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

func TestCoordinatorSyncsThenRefreshes(t *testing.T) {
	st := storetest.NewMemory()
	argo := &fakeSyncer{}
	c := testCoordinator(t, st, &fakeRefresher{}, 10*time.Millisecond)
	c.opts.Argo = argo
	c.opts.Sync = true
	c.Start(context.Background())
	defer c.Close()
	if err := st.UpsertAppRefs(context.Background(), testApp("apply", "helm/apply", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
	waitFor(t, func() bool {
		refresh, syncCount, _ := argo.calls()
		return refresh == 2 && syncCount == 1
	})
	_, _, order := argo.calls()
	if len(order) != 3 || order[0] != "refresh" || order[1] != "sync" || order[2] != "refresh" {
		t.Fatalf("call order = %v", order)
	}
	waitFor(t, func() bool {
		refresh, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_refresh"})
		synced, syncErr := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_sync"})
		return err == nil && syncErr == nil && len(refresh.Records) == 1 && len(synced.Records) == 1 &&
			refresh.Records[0].Decision == "allow" && synced.Records[0].Decision == "allow"
	})
}

func TestCoordinatorSkipsSyncOnReconcile(t *testing.T) {
	st := storetest.NewMemory()
	if err := st.UpsertAppRefs(context.Background(), testApp("reconcile", "helm/reconcile", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	argo := &fakeSyncer{}
	c := testCoordinator(t, st, &fakeRefresher{}, 10*time.Millisecond)
	c.opts.Argo = argo
	c.opts.Sync = true
	c.opts.DisableReconciliation = false
	c.Start(context.Background())
	defer c.Close()
	waitFor(t, func() bool { refresh, _, _ := argo.calls(); return refresh == 1 })
	time.Sleep(50 * time.Millisecond)
	refresh, syncCount, _ := argo.calls()
	if refresh != 1 || syncCount != 0 {
		t.Fatalf("reconcile calls = refresh:%d sync:%d", refresh, syncCount)
	}
	records, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_sync"})
	if err != nil {
		t.Fatalf("list sync audit: %v", err)
	}
	if len(records.Records) != 0 {
		t.Fatalf("reconcile audited argo_sync: %+v", records.Records)
	}
}

func TestCoordinatorSkipsSyncWhenRefreshFails(t *testing.T) {
	st := storetest.NewMemory()
	argo := &fakeSyncer{refreshResults: []error{&StatusError{Status: http.StatusForbidden}}}
	c := testCoordinator(t, st, &fakeRefresher{}, 10*time.Millisecond)
	c.opts.Argo = argo
	c.opts.Sync = true
	c.Start(context.Background())
	defer c.Close()
	if err := st.UpsertAppRefs(context.Background(), testApp("broken", "helm/broken", "payments/dev/database#password")); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
	waitFor(t, func() bool {
		result, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_refresh"})
		return err == nil && len(result.Records) == 1 && result.Records[0].Decision == "error"
	})
	refresh, syncCount, order := argo.calls()
	if refresh != 1 || syncCount != 0 || len(order) != 1 || order[0] != "refresh" {
		t.Fatalf("refresh error still synced: %v (refresh=%d sync=%d)", order, refresh, syncCount)
	}
	result, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_sync"})
	if err != nil {
		t.Fatalf("list sync audit: %v", err)
	}
	if len(result.Records) != 0 {
		t.Fatalf("refresh error audited argo_sync: %+v", result.Records)
	}
}

func TestCoordinatorSyncFailureAndConflictAudit(t *testing.T) {
	t.Run("error", func(t *testing.T) {
		st := storetest.NewMemory()
		argo := &fakeSyncer{syncResults: []error{&StatusError{Status: http.StatusForbidden}}}
		c := testCoordinator(t, st, &fakeRefresher{}, 10*time.Millisecond)
		c.opts.Argo = argo
		c.opts.Sync = true
		c.Start(context.Background())
		defer c.Close()
		if err := st.UpsertAppRefs(context.Background(), testApp("sync-fail", "helm/sync-fail", "payments/dev/database#password")); err != nil {
			t.Fatalf("upsert: %v", err)
		}
		c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
		waitFor(t, func() bool {
			result, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_sync"})
			return err == nil && len(result.Records) == 1 && result.Records[0].Decision == "error"
		})
		waitFor(t, func() bool {
			refresh, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_refresh"})
			return err == nil && len(refresh.Records) == 1 && refresh.Records[0].Decision == "allow"
		})
	})
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "conflict-409", err: &StatusError{Status: http.StatusConflict}},
		{name: "conflict-400", err: &StatusError{Status: http.StatusBadRequest, Message: "another operation is already in progress", Operation: "sync"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := storetest.NewMemory()
			argo := &fakeSyncer{syncResults: []error{tc.err}}
			c := testCoordinator(t, st, &fakeRefresher{}, 10*time.Millisecond)
			c.opts.Argo = argo
			c.opts.Sync = true
			c.Start(context.Background())
			defer c.Close()
			if err := st.UpsertAppRefs(context.Background(), testApp("sync-busy", "helm/sync-busy", "payments/dev/database#password")); err != nil {
				t.Fatalf("upsert: %v", err)
			}
			c.Enqueue(Change{Kind: KindFieldSet, Project: "payments", Env: "dev", Secret: "database", Field: "password"})
			waitFor(t, func() bool {
				result, err := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_sync"})
				refresh, refreshErr := st.ListAudit(context.Background(), audit.ListOptions{Op: "argo_refresh"})
				return err == nil && refreshErr == nil && len(result.Records) == 1 && len(refresh.Records) == 1 &&
					result.Records[0].Decision == "allow" && refresh.Records[0].Decision == "allow"
			})
			refresh, syncCount, order := argo.calls()
			if refresh != 2 || syncCount != 1 || len(order) != 3 || order[0] != "refresh" || order[1] != "sync" || order[2] != "refresh" {
				t.Fatalf("calls = %v (refresh=%d sync=%d)", order, refresh, syncCount)
			}
		})
	}
}

func TestArgoClientSync(t *testing.T) {
	old := syncPollInterval
	syncPollInterval = time.Millisecond
	t.Cleanup(func() { syncPollInterval = old })

	var method, path, query, auth, contentType, body string
	var getPath, getQuery, getAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			method, path, query, auth = r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
			contentType = r.Header.Get("Content-Type")
			raw, _ := io.ReadAll(r.Body)
			body = string(raw)
			w.WriteHeader(http.StatusOK)
			return
		}
		getPath, getQuery, getAuth = r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":{"operationState":{"phase":"Succeeded"}}}`))
	}))
	defer srv.Close()

	client := NewArgoClient(srv.URL, "argo-token", "argocd", srv.Client())
	if err := client.Sync(context.Background(), store.AppRef{AppName: "blackbox", AppNamespace: "argocd"}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if method != http.MethodPost || path != "/api/v1/applications/blackbox/sync" || query != "" || auth != "Bearer argo-token" {
		t.Fatalf("method=%q path=%q query=%q auth=%q", method, path, query, auth)
	}
	if getPath != "/api/v1/applications/blackbox" || getQuery != "appNamespace=argocd" || getAuth != "Bearer argo-token" {
		t.Fatalf("get path=%q query=%q auth=%q", getPath, getQuery, getAuth)
	}
	if !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("content-type = %q", contentType)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
	if payload["name"] != "blackbox" || payload["appNamespace"] != "argocd" || payload["prune"] != false || payload["dryRun"] != false {
		t.Fatalf("payload = %#v (body=%s)", payload, body)
	}
	if len(payload) != 4 {
		t.Fatalf("unexpected sync body fields: %#v", payload)
	}
}

func TestArgoClientSyncWaitsForCompletion(t *testing.T) {
	old := syncPollInterval
	syncPollInterval = time.Millisecond
	t.Cleanup(func() { syncPollInterval = old })

	gets := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusOK)
			return
		}
		gets++
		w.Header().Set("Content-Type", "application/json")
		if gets == 1 {
			_, _ = w.Write([]byte(`{"status":{"operationState":{"phase":"Running"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":{"operationState":{"phase":"Succeeded"}}}`))
	}))
	defer srv.Close()

	client := NewArgoClient(srv.URL, "token", "argocd", srv.Client())
	if err := client.Sync(context.Background(), store.AppRef{AppName: "blackbox"}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if gets != 2 {
		t.Fatalf("status polls = %d, want 2", gets)
	}
}

func TestArgoClientSyncWaitFailure(t *testing.T) {
	old := syncPollInterval
	syncPollInterval = time.Millisecond
	t.Cleanup(func() { syncPollInterval = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":{"operationState":{"phase":"Failed","message":"hook failed"}}}`))
	}))
	defer srv.Close()

	client := NewArgoClient(srv.URL, "token", "argocd", srv.Client())
	err := client.Sync(context.Background(), store.AppRef{AppName: "blackbox"})
	var syncErr *SyncError
	if !errors.As(err, &syncErr) || syncErr.Phase != "Failed" || !strings.Contains(err.Error(), "hook failed") {
		t.Fatalf("error = %v", err)
	}
}

func TestArgoClientSyncExistingOperationRetries(t *testing.T) {
	old := syncPollInterval
	syncPollInterval = time.Millisecond
	t.Cleanup(func() { syncPollInterval = old })

	posts, gets := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts++
			if posts == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"message":"another operation is already in progress"}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		gets++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":{"operationState":{"phase":"Succeeded"}}}`))
	}))
	defer srv.Close()

	client := NewArgoClient(srv.URL, "token", "argocd", srv.Client())
	if err := client.Sync(context.Background(), store.AppRef{AppName: "blackbox"}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if posts != 2 || gets != 2 {
		t.Fatalf("posts=%d gets=%d, want 2/2", posts, gets)
	}
}

func TestArgoClientSyncStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"name is required"}`))
	}))
	defer srv.Close()
	client := NewArgoClient(srv.URL, "token", "argocd", srv.Client())
	err := client.Sync(context.Background(), store.AppRef{AppName: "blackbox"})
	var status *StatusError
	if !errors.As(err, &status) || status.Status != http.StatusBadRequest || status.Operation != "sync" {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(err.Error(), "argo sync HTTP 400: name is required") {
		t.Fatalf("error text = %q", err.Error())
	}
}

func TestArgoClientRefreshStatusErrorOperation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"permission denied"}`))
	}))
	defer srv.Close()
	client := NewArgoClient(srv.URL, "token", "argocd", srv.Client())
	err := client.Refresh(context.Background(), store.AppRef{AppName: "blackbox"})
	var status *StatusError
	if !errors.As(err, &status) || status.Status != http.StatusForbidden || status.Operation != "refresh" || !strings.Contains(err.Error(), "argo refresh HTTP 403: permission denied") {
		t.Fatalf("error = %v", err)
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
