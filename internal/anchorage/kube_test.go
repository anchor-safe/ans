package anchorage

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

type fakeKube struct {
	mu      sync.Mutex
	secret  *kubeSecret
	rev     int
	creates int
	updates int
}

func (f *fakeKube) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/namespaces/ns/secrets/keyset", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer kube-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.secret == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(f.secret)
	})
	mux.HandleFunc("POST /api/v1/namespaces/ns/secrets", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.secret != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		var secret kubeSecret
		_ = json.NewDecoder(r.Body).Decode(&secret)
		f.rev++
		secret.Metadata.ResourceVersion = strconv.Itoa(f.rev)
		f.secret = &secret
		f.creates++
		_ = json.NewEncoder(w).Encode(secret)
	})
	mux.HandleFunc("PUT /api/v1/namespaces/ns/secrets/keyset", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var secret kubeSecret
		_ = json.NewDecoder(r.Body).Decode(&secret)
		if f.secret == nil || secret.Metadata.ResourceVersion != f.secret.Metadata.ResourceVersion {
			w.WriteHeader(http.StatusConflict)
			return
		}
		f.rev++
		secret.Metadata.ResourceVersion = strconv.Itoa(f.rev)
		f.secret = &secret
		f.updates++
		_ = json.NewEncoder(w).Encode(secret)
	})
	return mux
}

func testKubeStore(t *testing.T, fake *fakeKube) *KubeStore {
	t.Helper()
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("kube-token\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}
	store, err := NewKubeStore(KubeOptions{Namespace: "ns", Name: "keyset", BaseURL: srv.URL, TokenFile: tokenFile})
	if err != nil {
		t.Fatalf("NewKubeStore: %v", err)
	}
	return store
}

func TestKubeStoreCreateThenUpdate(t *testing.T) {
	fake := &fakeKube{}
	store := testKubeStore(t, fake)
	if _, err := store.Load(); !errors.Is(err, ErrStoreEmpty) {
		t.Fatalf("empty load err = %v", err)
	}
	exists, err := store.Exists()
	if err != nil || exists {
		t.Fatalf("exists = %v, %v", exists, err)
	}
	if err := store.Save([]byte("first")); err != nil {
		t.Fatalf("create: %v", err)
	}
	raw, err := store.Load()
	if err != nil || string(raw) != "first" {
		t.Fatalf("load = %s, %v", raw, err)
	}
	if err := store.Save([]byte("second")); err != nil {
		t.Fatalf("update: %v", err)
	}
	raw, err = store.Load()
	if err != nil || string(raw) != "second" {
		t.Fatalf("load after update = %s, %v", raw, err)
	}
	if fake.creates != 1 || fake.updates != 1 {
		t.Fatalf("creates = %d, updates = %d", fake.creates, fake.updates)
	}
	if fake.secret == nil || string(fake.secret.Data[secretKeyName]) != "second" {
		t.Fatalf("secret data = %+v", fake.secret)
	}
	if store.Path() != "ns/keyset" {
		t.Fatalf("path = %q", store.Path())
	}
}

func TestKubeStoreEmptySecretIsEmpty(t *testing.T) {
	fake := &fakeKube{secret: &kubeSecret{Metadata: kubeMetadata{ResourceVersion: "1"}, Data: map[string][]byte{"other": []byte("x")}}}
	store := testKubeStore(t, fake)
	if _, err := store.Load(); !errors.Is(err, ErrStoreEmpty) {
		t.Fatalf("load err = %v", err)
	}
}
