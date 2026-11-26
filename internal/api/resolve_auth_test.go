package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestResolveAuthorizationAllOrNothing(t *testing.T) {
	env := newAuthEnv(t)
	seed := map[string]string{"payments/a": "one", "payments/b": "two", "billing/c": "three"}
	for ref, value := range seed {
		parts := strings.SplitN(ref, "/", 2)
		path := "/v1/projects/" + parts[0] + "/fields/" + parts[1]
		resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, path, `{"value":"`+value+`"}`, testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("seed %s: %d %s", ref, resp.StatusCode, body)
		}
	}
	const token = "viewer-token-0123456789"
	env.identity(t, "viewer", token, false, map[string]authz.Role{"payments": authz.RoleViewer})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/resolve",
		`{"refs":[{"project":"payments","field":"a"},{"project":"billing","field":"c"}]}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mixed resolve: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), `"values"`) {
		t.Fatalf("forbidden response carries values: %s", body)
	}
	var envelope struct {
		Error struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if envelope.Error.Code != "forbidden" {
		t.Fatalf("code = %q", envelope.Error.Code)
	}
	forbidden, _ := envelope.Error.Details["forbidden"].([]any)
	if len(forbidden) != 1 || forbidden[0] != "billing#c" {
		t.Fatalf("forbidden = %v", envelope.Error.Details["forbidden"])
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/resolve",
		`{"refs":[{"project":"payments","field":"a"},{"project":"payments","field":"b"}]}`, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed resolve: %d %s", resp.StatusCode, body)
	}
	var ok struct {
		Values map[string]string `json:"values"`
	}
	if err := json.Unmarshal(body, &ok); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ok.Values["payments#a"] != "one" || ok.Values["payments#b"] != "two" {
		t.Fatalf("values = %v", ok.Values)
	}
}
