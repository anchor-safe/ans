package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/config"
)

func TestAnchorageAdminClientStatusAndBackups(t *testing.T) {
	const token = "anchorage-admin-token"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/anchorage/status":
			_, _ = w.Write([]byte(`{"state":"underway","initialized":true,"version":3,"backup":{"last_at":"2026-12-15T10:00:00Z","last_error":""}}`))
		case "/v1/anchorage/backups":
			_, _ = w.Write([]byte(`{"objects":[{"key":"ans-prod/latest.json","size":123,"last_modified":"2026-12-15T10:00:00Z"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := newAnchorageAdminClient(config.Config{AnchorageURL: srv.URL, AnchorageToken: token})
	if err != nil {
		t.Fatalf("newAnchorageAdminClient: %v", err)
	}
	status, err := client.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !status.Enabled || status.State != "underway" || status.Version != 3 || status.Backup == nil || !status.Backup.Enabled || status.Backup.LastAt == nil {
		t.Fatalf("status = %+v", status)
	}
	objects, err := client.Backups(context.Background())
	if err != nil {
		t.Fatalf("Backups: %v", err)
	}
	if len(objects) != 1 || objects[0].Key != "ans-prod/latest.json" || objects[0].Size != 123 || objects[0].LastModified.IsZero() {
		t.Fatalf("objects = %+v", objects)
	}
}

func TestAnchorageAdminClientDisabledBackup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/anchorage/status":
			_, _ = w.Write([]byte(`{"state":"moored","initialized":true,"version":1}`))
		case "/v1/anchorage/backups":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"code":"backup_disabled","message":"anchorage envelope backup is not configured"}}`))
		}
	}))
	t.Cleanup(srv.Close)

	client, err := newAnchorageAdminClient(config.Config{AnchorageURL: srv.URL, AnchorageToken: "token"})
	if err != nil {
		t.Fatalf("newAnchorageAdminClient: %v", err)
	}
	status, err := client.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Backup == nil || status.Backup.Enabled {
		t.Fatalf("status backup = %+v", status.Backup)
	}
	if _, err := client.Backups(context.Background()); !errors.Is(err, api.ErrAnchorageBackupDisabled) {
		t.Fatalf("Backups err = %v", err)
	}
}

func TestAnchorageAdminClientRequiresToken(t *testing.T) {
	if _, err := newAnchorageAdminClient(config.Config{AnchorageURL: "http://anchorage:8090"}); err == nil {
		t.Fatal("missing token was accepted")
	}
}
