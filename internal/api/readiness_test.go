package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type leaderStub struct {
	info api.LeaderInfo
	err  error
}

func (l leaderStub) Leader(context.Context) (api.LeaderInfo, error) { return l.info, l.err }

func TestReadinessRequiresKnownLeader(t *testing.T) {
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	for _, tc := range []struct {
		name   string
		leader leaderStub
		status int
		reason string
	}{
		{"no leader", leaderStub{}, http.StatusServiceUnavailable, "raft_unavailable"},
		{"follower with leader", leaderStub{info: api.LeaderInfo{URL: "http://leader:8080"}}, http.StatusOK, ""},
		{"leader", leaderStub{info: api.LeaderInfo{IsLeader: true}}, http.StatusOK, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, err := api.New(api.Options{
				Store:  storetest.NewMemory(),
				Keys:   keys,
				Token:  testToken,
				Leader: tc.leader,
			})
			if err != nil {
				t.Fatalf("api.New: %v", err)
			}
			hs := httptest.NewServer(server)
			defer hs.Close()
			resp, err := http.Get(hs.URL + "/readyz")
			if err != nil {
				t.Fatalf("readyz: %v", err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, tc.status, body)
			}
			if tc.reason != "" && !strings.Contains(string(body), tc.reason) {
				t.Fatalf("body = %s, want reason %q", body, tc.reason)
			}
		})
	}
}
