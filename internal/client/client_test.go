package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPutAndGetField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization header = %q", got)
		}
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/projects/payments/envs/dev/secrets/main/fields/db-password":
			_ = json.NewEncoder(w).Encode(map[string]any{"project_revision": 3, "secret_revision": 2})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments/envs/dev/secrets/main/fields/db-password":
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "secret": "main", "field": "db-password", "value": "s3cr3t", "revision": 2, "project_revision": 3})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	projectRev, secretRev, err := c.PutField(ctx, "payments", "dev", "main", "db-password", "s3cr3t")
	if err != nil {
		t.Fatalf("PutField: %v", err)
	}
	if projectRev != 3 || secretRev != 2 {
		t.Fatalf("revisions = %d/%d", projectRev, secretRev)
	}

	value, rev, err := c.GetField(ctx, "payments", "dev", "main", "db-password")
	if err != nil {
		t.Fatalf("GetField: %v", err)
	}
	if value != "s3cr3t" || rev != 2 {
		t.Fatalf("got %q at revision %d", value, rev)
	}
}

func TestSecretAndProjectMethods(t *testing.T) {
	var putSecretBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "payments", "revision": 1})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"project": "payments", "revision": 4,
				"envs": map[string]any{"dev": map[string]any{"secrets": map[string]any{"main": map[string]any{"revision": 2, "fields": []string{"a"}}}}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/payments/envs/dev/secrets":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "secret": "main", "revision": 1, "project_revision": 2})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments/envs/dev/secrets/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "secret": "main", "revision": 2, "project_revision": 4, "fields": map[string]string{"a": "one"}})
		case r.Method == http.MethodPut && r.URL.Path == "/v1/projects/payments/envs/dev/secrets/main":
			_ = json.NewDecoder(r.Body).Decode(&putSecretBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"project_revision": 5, "secret_revision": 3})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/payments/envs/dev/secrets/main":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/payments":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	rev, err := c.CreateProject(ctx, "payments")
	if err != nil || rev != 1 {
		t.Fatalf("CreateProject: %d %v", rev, err)
	}
	project, err := c.GetProject(ctx, "payments")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if project.Revision != 4 || project.Envs["dev"].Secrets["main"].Revision != 2 || len(project.Envs["dev"].Secrets["main"].Fields) != 1 {
		t.Fatalf("project = %+v", project)
	}
	secretRev, projectRev, err := c.CreateSecret(ctx, "payments", "dev", "main")
	if err != nil || secretRev != 1 || projectRev != 2 {
		t.Fatalf("CreateSecret: %d/%d %v", secretRev, projectRev, err)
	}
	secret, err := c.GetSecret(ctx, "payments", "dev", "main")
	if err != nil || secret.Fields["a"] != "one" || secret.Revision != 2 {
		t.Fatalf("GetSecret: %+v %v", secret, err)
	}
	projectRev, secretRev, err = c.PutSecret(ctx, "payments", "dev", "main", 2, map[string]string{"a": "b"})
	if err != nil || projectRev != 5 || secretRev != 3 {
		t.Fatalf("PutSecret: %d/%d %v", projectRev, secretRev, err)
	}
	if putSecretBody["if_revision"] != float64(2) {
		t.Fatalf("if_revision body = %v", putSecretBody)
	}
	if err := c.DeleteSecret(ctx, "payments", "dev", "main"); err != nil {
		t.Fatalf("DeleteSecret: %v", err)
	}
	if err := c.DeleteProject(ctx, "payments"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
}

func TestResolveSendsRefs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Refs []map[string]string `json:"refs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode refs: %v", err)
		}
		if len(body.Refs) != 2 {
			t.Errorf("refs = %d", len(body.Refs))
		}
		if body.Refs[0]["secret"] != "main" || body.Refs[0]["field"] != "a" {
			t.Errorf("first ref = %v", body.Refs[0])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"revisions": map[string]uint64{"payments/dev/main": 3},
			"values":    map[string]string{"payments/dev/main#a": "1", "payments/dev/main#b": "2"},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	values, err := c.Resolve(context.Background(), []Ref{
		{Project: "payments", Env: "dev", Secret: "main", Field: "a"},
		{Project: "payments", Env: "dev", Secret: "main", Field: "b"},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if values["payments/dev/main#a"] != "1" || values["payments/dev/main#b"] != "2" {
		t.Fatalf("values = %v", values)
	}
}

func TestErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    "not_found",
				"message": "field not found",
				"details": map[string]any{"missing": []string{"payments/dev/main#x"}},
			},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, _, err = c.GetField(context.Background(), "payments", "dev", "main", "x")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !IsNotFound(err) {
		t.Fatalf("IsNotFound(%v) = false", err)
	}
	var apiErr *Error
	if !asError(err, &apiErr) {
		t.Fatalf("not an *Error: %T", err)
	}
	if apiErr.Code != "not_found" || apiErr.Status != 404 {
		t.Fatalf("unexpected error: %+v", apiErr)
	}
}

func TestUsageCheckAndCopyMethods(t *testing.T) {
	var usageBody map[string]any
	var checkBody map[string]any
	var copyBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/check":
			_ = json.NewDecoder(r.Body).Decode(&checkBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/usages":
			_ = json.NewDecoder(r.Body).Decode(&usageBody)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments/envs/dev/secrets/main/refs":
			_ = json.NewEncoder(w).Encode(map[string]any{"usages": []map[string]any{{
				"kind": "ansible", "name": "db-prod", "owner": "dba-team",
				"registered_by": "registrar", "source_path": "playbooks/db.yml",
				"refs": []string{"payments/dev/main#a"},
			}}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/payments/envs/dev/secrets/main/copy":
			_ = json.NewDecoder(r.Body).Decode(&copyBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "env": "prod", "secret": "database", "revision": 1, "project_revision": 9})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	refs := []Ref{{Project: "payments", Env: "dev", Secret: "main", Field: "a"}}
	if err := c.Check(ctx, refs); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if got := checkBody["refs"]; got == nil {
		t.Fatalf("check body = %v", checkBody)
	}
	if err := c.UpsertUsage(ctx, Usage{
		Kind: "ansible", Name: "db-prod", Owner: "dba-team",
		SourcePath: "playbooks/db.yml", Refs: []string{"payments/dev/main#a"},
	}); err != nil {
		t.Fatalf("UpsertUsage: %v", err)
	}
	if usageBody["kind"] != "ansible" || usageBody["name"] != "db-prod" || usageBody["owner"] != "dba-team" {
		t.Fatalf("usage body = %v", usageBody)
	}
	usages, err := c.SecretRefs(ctx, "payments", "dev", "main")
	if err != nil || len(usages) != 1 || usages[0].Kind != "ansible" || usages[0].RegisteredBy != "registrar" || usages[0].Refs[0] != "payments/dev/main#a" {
		t.Fatalf("SecretRefs = %+v, %v", usages, err)
	}
	res, err := c.CopySecret(ctx, "payments", "dev", "main", "prod", "database", true)
	if err != nil || res.Env != "prod" || res.Secret != "database" || res.Revision != 1 || res.ProjectRevision != 9 {
		t.Fatalf("CopySecret = %+v, %v", res, err)
	}
	if copyBody["target_env"] != "prod" || copyBody["target_secret"] != "database" || copyBody["overwrite"] != true {
		t.Fatalf("copy body = %v", copyBody)
	}
}

func TestNewRejectsBadURL(t *testing.T) {
	for _, base := range []string{"", "not-a-url", "/relative"} {
		if _, err := New(base, "token"); err == nil {
			t.Fatalf("expected %q to be rejected", base)
		}
	}
}

func TestClusterMethods(t *testing.T) {
	var removeBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/cluster":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cluster_id": "cluster-1", "store_id": "store-1", "leader": "n0",
				"term": 7, "applied_index": 42,
				"members": []map[string]any{
					{"id": "n0", "address": "n0:8300", "voter": true, "leader": true},
					{"id": "n1", "address": "n1:8300", "voter": true},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/cluster/voters":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["api_url"] == nil || body["api_url"] == "" {
				w.WriteHeader(http.StatusAccepted)
				_ = json.NewEncoder(w).Encode(map[string]any{"added": true, "catching_up": true})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"added": true, "catching_up": false})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/cluster/voters/n1/remove":
			_ = json.NewDecoder(r.Body).Decode(&removeBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"removed": true})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/cluster/leader-transfer":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["id"] != "n1" {
				t.Errorf("transfer body = %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"transferred": true})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	status, err := c.ClusterStatus(ctx)
	if err != nil {
		t.Fatalf("ClusterStatus: %v", err)
	}
	if status.ClusterID != "cluster-1" || status.StoreID != "store-1" || status.Leader == nil || *status.Leader != "n0" {
		t.Fatalf("status = %+v", status)
	}
	if len(status.Members) != 2 || !status.Members[0].Leader || status.Members[1].Leader {
		t.Fatalf("members = %+v", status.Members)
	}

	catchingUp, err := c.AddVoter(ctx, "n2", "n2:8300", "")
	if err != nil {
		t.Fatalf("AddVoter: %v", err)
	}
	if !catchingUp {
		t.Fatal("AddVoter without api_url must report catching up")
	}
	catchingUp, err = c.AddVoter(ctx, "n2", "n2:8300", "http://n2:8080")
	if err != nil {
		t.Fatalf("AddVoter with api_url: %v", err)
	}
	if catchingUp {
		t.Fatal("AddVoter with api_url must report caught up")
	}

	if err := c.RemoveVoter(ctx, "n1", true); err != nil {
		t.Fatalf("RemoveVoter: %v", err)
	}
	if removeBody["dead"] != true {
		t.Fatalf("remove body = %v", removeBody)
	}
	if err := c.TransferLeader(ctx, "n1"); err != nil {
		t.Fatalf("TransferLeader: %v", err)
	}
}

func asError(err error, target **Error) bool {
	e, ok := err.(*Error)
	if ok {
		*target = e
	}
	return ok
}

func TestIdentityMethods(t *testing.T) {
	var createBody map[string]any
	var rotateBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/identities":
			createBody = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "id-1", "name": "alice", "token": "ans_secret",
				"expires_at": "2027-02-25T00:00:00Z", "expired": false,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/identities":
			_ = json.NewEncoder(w).Encode(map[string]any{"identities": []map[string]any{{
				"id": "id-1", "name": "alice", "expires_at": nil, "expired": false,
			}}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/identities/id-1/rotate":
			rotateBody = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&rotateBody)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "id-1", "name": "alice", "token": "ans_new",
				"expires_at": "2027-02-25T00:00:00Z", "expired": false,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	expires := int64(3600)
	created, err := c.CreateIdentity(ctx, "alice", false, nil, &expires)
	if err != nil {
		t.Fatalf("CreateIdentity: %v", err)
	}
	if created.Token != "ans_secret" || created.ExpiresAt == nil || created.Expired {
		t.Fatalf("created = %+v", created)
	}
	if createBody["expires_in"] != float64(3600) {
		t.Fatalf("create body = %v", createBody)
	}

	if _, err := c.CreateIdentity(ctx, "alice", false, nil, nil); err != nil {
		t.Fatalf("CreateIdentity without expiry: %v", err)
	}
	if _, ok := createBody["expires_in"]; ok {
		t.Fatalf("create body without expiry = %v", createBody)
	}

	list, err := c.ListIdentities(ctx)
	if err != nil {
		t.Fatalf("ListIdentities: %v", err)
	}
	if len(list) != 1 || list[0].ExpiresAt != nil || list[0].Expired {
		t.Fatalf("list = %+v", list)
	}

	rotated, err := c.RotateIdentity(ctx, "id-1", &expires)
	if err != nil {
		t.Fatalf("RotateIdentity: %v", err)
	}
	if rotated.Token != "ans_new" || rotated.ExpiresAt == nil {
		t.Fatalf("rotated = %+v", rotated)
	}
	if rotateBody["expires_in"] != float64(3600) {
		t.Fatalf("rotate body = %v", rotateBody)
	}
	if _, err := c.RotateIdentity(ctx, "id-1", nil); err != nil {
		t.Fatalf("RotateIdentity without expiry: %v", err)
	}
	if len(rotateBody) != 0 {
		t.Fatalf("rotate body without expiry = %v", rotateBody)
	}
}
