package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnchorageCallReadsStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v1/anchorage/status" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(anchorageStatus{State: "underway", Initialized: true, Version: 2, PrimaryKeyID: 7, KeyIDs: []uint32{7, 8}})
	}))
	defer server.Close()

	status, err := anchorageCall(&globals{backend: server.URL, token: "test-token"}, http.MethodGet, "/v1/anchorage/status", nil)
	if err != nil {
		t.Fatalf("anchorageCall: %v", err)
	}
	if status.State != "underway" || status.Version != 2 || status.PrimaryKeyID != 7 || len(status.KeyIDs) != 2 {
		t.Fatalf("status = %+v", status)
	}
}

func TestAnchorageCallReturnsErrorEnvelope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"code": "anchorage_moored", "message": "the anchorage is moored"},
		})
	}))
	defer server.Close()

	_, err := anchorageCall(&globals{backend: server.URL, token: "test-token"}, http.MethodGet, "/v1/anchorage/status", nil)
	if err == nil || !strings.Contains(err.Error(), "anchorage_moored") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnchorageCallSendsInit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["init"] != true || body["passphrase"] != "pass" {
			t.Fatalf("body = %+v", body)
		}
		_ = json.NewEncoder(w).Encode(anchorageStatus{State: "underway", Initialized: true, Version: 1})
	}))
	defer server.Close()
	status, err := anchorageCall(&globals{backend: server.URL, token: "test-token"}, http.MethodPost, "/v1/anchorage/cast-off", map[string]any{"passphrase": "pass", "init": true})
	if err != nil {
		t.Fatalf("anchorageCall: %v", err)
	}
	if status.State != "underway" {
		t.Fatalf("status = %+v", status)
	}
}

func TestReadAnchoragePassphrase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passphrase")
	if err := os.WriteFile(path, []byte("correct horse battery staple\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := readAnchoragePassphrase(path)
	if err != nil {
		t.Fatalf("readAnchoragePassphrase: %v", err)
	}
	if got != "correct horse battery staple" {
		t.Fatalf("passphrase = %q", got)
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatalf("write empty: %v", err)
	}
	if _, err := readAnchoragePassphrase(empty); err == nil {
		t.Fatal("empty passphrase was accepted")
	}
}
