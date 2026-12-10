package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store"
)

func TestKeyReencryptRotatesCiphertext(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")
	original := newEnv(t, dir, keyPath)
	original.createProject(t, "payments")
	if resp, body := original.request(t, http.MethodPut, fieldPath("payments", testSecret, "password"), `{"value":"s3cr3t-value"}`, testToken); resp.StatusCode != http.StatusOK {
		t.Fatalf("seed field: %d %s", resp.StatusCode, body)
	}

	if _, _, err := crypto.RotateFile(keyPath, ""); err != nil {
		t.Fatalf("rotate key: %v", err)
	}
	rotatedKeys, err := crypto.Load(keyPath)
	if err != nil {
		t.Fatalf("load rotated key: %v", err)
	}
	rotated := newEnvWith(t, original.store, rotatedKeys)

	resp, body := rotated.request(t, http.MethodGet, "/v1/keys/status", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("key status: %d %s", resp.StatusCode, body)
	}
	var status struct {
		PrimaryKeyID uint32   `json:"primary_key_id"`
		KeyIDs       []uint32 `json:"key_ids"`
		Maintenance  bool     `json:"maintenance"`
		Rotation     struct {
			Running     bool   `json:"running"`
			Error       string `json:"error"`
			Reencrypted int    `json:"reencrypted"`
		} `json:"rotation"`
	}
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if len(status.KeyIDs) != 2 || status.PrimaryKeyID == 0 || status.Maintenance || status.Rotation.Running {
		t.Fatalf("status = %+v", status)
	}

	resp, body = rotated.request(t, http.MethodPost, "/v1/keys/reencrypt", "", testToken)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("reencrypt: %d %s", resp.StatusCode, body)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, body = rotated.request(t, http.MethodGet, "/v1/keys/status", "", testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("poll status: %d %s", resp.StatusCode, body)
		}
		if err := json.Unmarshal(body, &status); err != nil {
			t.Fatalf("decode status: %v", err)
		}
		if !status.Rotation.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("reencrypt did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.Maintenance {
		t.Fatal("maintenance remained enabled")
	}
	if status.Rotation.Error != "" || status.Rotation.Reencrypted != 1 {
		t.Fatalf("rotation status = %+v", status.Rotation)
	}

	resp, body = rotated.request(t, http.MethodGet, fieldPath("payments", testSecret, "password"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read after reencrypt: %d %s", resp.StatusCode, body)
	}
	var field struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &field); err != nil {
		t.Fatalf("decode field: %v", err)
	}
	if field.Value != "s3cr3t-value" {
		t.Fatalf("value = %q", field.Value)
	}
	projects, err := rotated.store.ListProjects(context.Background())
	if err != nil {
		t.Fatalf("list projects: %v", err)
	}
	if len(projects) != 1 {
		t.Fatalf("projects = %+v", projects)
	}
	keyID, ok := crypto.CiphertextKeyID(projects[0].Record.Ciphertext)
	if !ok || keyID != status.PrimaryKeyID {
		t.Fatalf("index key id = %d/%v, primary = %d", keyID, ok, status.PrimaryKeyID)
	}
	storeID, err := rotated.store.StoreID(context.Background())
	if err != nil {
		t.Fatalf("store id: %v", err)
	}
	err = rotated.store.ReadProject(context.Background(), "payments", func(reader store.ProjectReader) error {
		indexRecord, err := reader.Index()
		if err != nil {
			return err
		}
		index, err := rotatedKeys.DecryptIndex(storeID, "payments", indexRecord)
		if err != nil {
			return err
		}
		secretID := index.Envs["dev"].Secrets["main"].ID
		secretRecord, err := reader.Secret(secretID)
		if err != nil {
			return err
		}
		secretKeyID, ok := crypto.CiphertextKeyID(secretRecord.Ciphertext)
		if !ok || secretKeyID != status.PrimaryKeyID {
			t.Fatalf("secret key id = %d/%v, primary = %d", secretKeyID, ok, status.PrimaryKeyID)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read secret: %v", err)
	}
}
