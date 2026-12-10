package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireActiveBlocksValueRoutesDuringMaintenance(t *testing.T) {
	server := &Server{}
	server.maintenance.Store(true)
	called := false
	handler := server.requireActive(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/projects", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if called {
		t.Fatal("value handler ran during maintenance")
	}
}
