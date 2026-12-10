package api_test

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/refresh"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

type recordingSink struct {
	changes chan refresh.Change
}

func newRecordingSink() *recordingSink {
	return &recordingSink{changes: make(chan refresh.Change, 32)}
}

func (s *recordingSink) Enqueue(change refresh.Change) { s.changes <- change }

func nextChange(t *testing.T, sink *recordingSink) refresh.Change {
	t.Helper()
	select {
	case change := <-sink.changes:
		return change
	case <-time.After(time.Second):
		t.Fatal("no change was enqueued")
		return refresh.Change{}
	}
}

func assertNoChange(t *testing.T, sink *recordingSink) {
	t.Helper()
	select {
	case change := <-sink.changes:
		t.Fatalf("unexpected change: %+v", change)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestChangeDetection(t *testing.T) {
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	keys, err := crypto.LoadOrCreate(filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	sink := newRecordingSink()
	e := newEnvWithRefresh(t, st, keys, sink)
	e.createProject(t, "payments")

	resp, body := e.request(t, "PUT", fieldPath("payments", "main", "password"), `{"value":"one"}`, testToken)
	if resp.StatusCode != 200 {
		t.Fatalf("put field = %d %s", resp.StatusCode, body)
	}
	if change := nextChange(t, sink); change.Kind != refresh.KindFieldSet || change.Project != "payments" || change.Secret != "main" || change.Field != "password" {
		t.Fatalf("field change = %+v", change)
	}

	if resp, body := e.request(t, "PUT", fieldPath("payments", "main", "password"), `{"value":"one"}`, testToken); resp.StatusCode != 200 {
		t.Fatalf("same value = %d %s", resp.StatusCode, body)
	}
	assertNoChange(t, sink)

	if resp, body := e.request(t, "PUT", fieldPath("payments", "main", "password"), `{"value":"two"}`, testToken); resp.StatusCode != 200 {
		t.Fatalf("changed value = %d %s", resp.StatusCode, body)
	}
	if change := nextChange(t, sink); change.Kind != refresh.KindFieldSet {
		t.Fatalf("changed field = %+v", change)
	}

	if resp, body := e.request(t, "DELETE", fieldPath("payments", "main", "password"), "", testToken); resp.StatusCode != 204 {
		t.Fatalf("delete field = %d %s", resp.StatusCode, body)
	}
	if change := nextChange(t, sink); change.Kind != refresh.KindFieldDelete {
		t.Fatalf("deleted field = %+v", change)
	}

	resp, body = e.request(t, "POST", "/v1/projects/payments/envs/dev/secrets", `{"name":"other"}`, testToken)
	if resp.StatusCode != 201 {
		t.Fatalf("create secret = %d %s", resp.StatusCode, body)
	}
	if change := nextChange(t, sink); change.Kind != refresh.KindSecretChange || change.Secret != "other" {
		t.Fatalf("created secret = %+v", change)
	}

	resp, body = e.request(t, "PUT", secretPath("payments", "other"), `{"if_revision":1,"fields":{"a":"1"}}`, testToken)
	if resp.StatusCode != 200 {
		t.Fatalf("put secret = %d %s", resp.StatusCode, body)
	}
	if change := nextChange(t, sink); change.Kind != refresh.KindSecretChange {
		t.Fatalf("put secret = %+v", change)
	}
	var putResp struct {
		SecretRevision uint64 `json:"secret_revision"`
	}
	if err := json.Unmarshal(body, &putResp); err != nil {
		t.Fatalf("decode put secret: %v", err)
	}
	resp, body = e.request(t, "PUT", secretPath("payments", "other"), `{"if_revision":`+strconv.FormatUint(putResp.SecretRevision, 10)+`,"fields":{"a":"1"}}`, testToken)
	if resp.StatusCode != 200 {
		t.Fatalf("same secret = %d %s", resp.StatusCode, body)
	}
	assertNoChange(t, sink)

	if resp, body := e.request(t, "DELETE", secretPath("payments", "other"), "", testToken); resp.StatusCode != 204 {
		t.Fatalf("delete secret = %d %s", resp.StatusCode, body)
	}
	if change := nextChange(t, sink); change.Kind != refresh.KindSecretDelete {
		t.Fatalf("deleted secret = %+v", change)
	}

	e.createProject(t, "cleanup")
	if resp, body := e.request(t, "DELETE", "/v1/projects/cleanup", "", testToken); resp.StatusCode != 204 {
		t.Fatalf("delete project = %d %s", resp.StatusCode, body)
	}
	if change := nextChange(t, sink); change.Kind != refresh.KindProjectDelete || change.Project != "cleanup" {
		t.Fatalf("deleted project = %+v", change)
	}
}
