package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsExposition(t *testing.T) {
	m := New()
	m.HTTPRequests.WithLabelValues("GET", "200").Inc()
	m.HTTPDuration.WithLabelValues("GET").Observe(0.01)
	m.Ready.Set(1)
	m.AuditDropped.Inc()

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 {
		t.Fatalf("metrics status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"ans_http_requests_total",
		"ans_http_request_duration_seconds",
		"ans_ready 1",
		"ans_up 1",
		"ans_audit_dropped_total 1",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "secret") || strings.Contains(body, "token") {
		t.Fatalf("metrics leaked sensitive words:\n%s", body)
	}
}
