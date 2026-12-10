package crypto

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/model"
)

func testKeyRing(t *testing.T) *KeyRing {
	t.Helper()
	kr, err := Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return kr
}

func testID(t *testing.T) string {
	t.Helper()
	id, err := model.NewSecretID()
	if err != nil {
		t.Fatalf("NewSecretID: %v", err)
	}
	return id
}

func testIndex(t *testing.T, project string, revision uint64) (model.Index, string) {
	t.Helper()
	id := testID(t)
	index := model.NewIndex(project)
	index.Revision = revision
	env := model.NewEnvMeta("", time.Unix(1, 0))
	env.Secrets["database"] = model.SecretMeta{
		ID:        id,
		Revision:  1,
		UpdatedAt: time.Unix(1, 0).UTC(),
		Fields:    []string{"password"},
	}
	index.Envs["dev"] = env
	return index, id
}

func testSecret(t *testing.T, project, env, id string, revision uint64) model.SecretDocument {
	t.Helper()
	doc := model.NewSecretDocument(project, env, id, time.Unix(1, 0))
	doc.Revision = revision
	doc.Fields["password"] = model.FieldEntry{Value: "s3cr3t-value", UpdatedAt: time.Unix(1, 0).UTC()}
	return doc
}

func TestIndexRoundTrip(t *testing.T) {
	kr := testKeyRing(t)
	index, _ := testIndex(t, "payments", 3)

	rec, err := kr.EncryptIndex("store-1", "payments", index)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}
	if rec.Revision != 3 || rec.V != model.RecordVersion || rec.Alg != model.AlgTinkAES256GCM {
		t.Fatalf("unexpected record metadata: %+v", rec)
	}
	if len(rec.Ciphertext) == 0 {
		t.Fatal("empty ciphertext")
	}

	got, err := kr.DecryptIndex("store-1", "payments", rec)
	if err != nil {
		t.Fatalf("DecryptIndex: %v", err)
	}
	if got.Envs["dev"].Secrets["database"].ID == "" {
		t.Fatalf("metadata lost: %+v", got.Envs)
	}
}

func TestSecretRoundTrip(t *testing.T) {
	kr := testKeyRing(t)
	id := testID(t)
	doc := testSecret(t, "payments", "dev", id, 2)

	rec, err := kr.EncryptSecret("store-1", "payments", doc)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	got, err := kr.DecryptSecret("store-1", "payments", "dev", id, rec)
	if err != nil {
		t.Fatalf("DecryptSecret: %v", err)
	}
	if got.Fields["password"].Value != "s3cr3t-value" {
		t.Fatalf("value mismatch: %+v", got.Fields)
	}
}

func TestIndexDecryptRejectsRebinding(t *testing.T) {
	kr := testKeyRing(t)
	index, _ := testIndex(t, "payments", 1)
	rec, err := kr.EncryptIndex("store-1", "payments", index)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}

	tests := []struct {
		name     string
		storeID  string
		project  string
		revision uint64
	}{
		{"other store", "store-2", "payments", rec.Revision},
		{"other project", "store-1", "billing", rec.Revision},
		{"other revision", "store-1", "payments", rec.Revision + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := kr.DecryptIndex(tt.storeID, tt.project, model.Record{
				V: rec.V, Alg: rec.Alg, Revision: tt.revision, Ciphertext: rec.Ciphertext,
			})
			if !errors.Is(err, ErrDecrypt) {
				t.Fatalf("got %v, want ErrDecrypt", err)
			}
		})
	}
}

func TestSecretDecryptRejectsRebinding(t *testing.T) {
	kr := testKeyRing(t)
	id := testID(t)
	rec, err := kr.EncryptSecret("store-1", "payments", testSecret(t, "payments", "dev", id, 2))
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}

	if _, err := kr.DecryptSecret("store-2", "payments", "dev", id, rec); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("other store: %v", err)
	}
	if _, err := kr.DecryptSecret("store-1", "billing", "dev", id, rec); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("other project: %v", err)
	}
	if _, err := kr.DecryptSecret("store-1", "payments", "dev", testID(t), rec); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("other id: %v", err)
	}
	stale := rec
	stale.Revision++
	if _, err := kr.DecryptSecret("store-1", "payments", "dev", id, stale); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("other revision: %v", err)
	}
}

func TestIndexAndSecretAreNotInterchangeable(t *testing.T) {
	kr := testKeyRing(t)
	index, id := testIndex(t, "payments", 1)
	indexRecord, err := kr.EncryptIndex("store-1", "payments", index)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}
	secretRecord, err := kr.EncryptSecret("store-1", "payments", testSecret(t, "payments", "dev", id, 1))
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	if _, err := kr.DecryptSecret("store-1", "payments", "dev", id, indexRecord); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("index opened as secret: %v", err)
	}
	if _, err := kr.DecryptIndex("store-1", "payments", secretRecord); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("secret opened as index: %v", err)
	}
}

func TestDecryptRejectsCorruptCiphertext(t *testing.T) {
	kr := testKeyRing(t)
	rec := model.Record{V: model.RecordVersion, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte("garbage")}
	if _, err := kr.DecryptIndex("store-1", "payments", rec); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("index: got %v, want ErrDecrypt", err)
	}
	if _, err := kr.DecryptSecret("store-1", "payments", "dev", testID(t), rec); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("secret: got %v, want ErrDecrypt", err)
	}
}

func TestDecryptRejectsUnknownRecordVersion(t *testing.T) {
	kr := testKeyRing(t)
	rec := model.Record{V: 99}
	if _, err := kr.DecryptIndex("store-1", "payments", rec); !errors.Is(err, model.ErrCorrupt) {
		t.Fatalf("index: got %v, want ErrCorrupt", err)
	}
	if _, err := kr.DecryptSecret("store-1", "payments", "dev", testID(t), rec); !errors.Is(err, model.ErrCorrupt) {
		t.Fatalf("secret: got %v, want ErrCorrupt", err)
	}
}

func TestLoadMissingKeyDoesNotCreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "master.key")
	if _, err := Load(path); err == nil {
		t.Fatal("Load missing key succeeded")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load created the key: %v", err)
	}
}

func TestLoadRejectsLoosePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.key")
	if _, err := Create(path); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	if _, err := Load(path); !errors.Is(err, ErrKeyPermissions) {
		t.Fatalf("got %v, want ErrKeyPermissions", err)
	}
}

func TestLoadOrCreateIsStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.key")
	first, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("first LoadOrCreate: %v", err)
	}
	index, _ := testIndex(t, "payments", 1)
	rec, err := first.EncryptIndex("store-1", "payments", index)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}

	second, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("second LoadOrCreate: %v", err)
	}
	if _, err := second.DecryptIndex("store-1", "payments", rec); err != nil {
		t.Fatalf("key did not survive reload: %v", err)
	}
}

func TestEncryptRejectsOversizedDocuments(t *testing.T) {
	keys := testKeyRing(t)
	index := model.NewIndex("payments")
	env := model.NewEnvMeta("", time.Unix(1, 0))
	env.Secrets["huge"] = model.SecretMeta{ID: strings.Repeat("a", 32), Revision: 1, Fields: []string{strings.Repeat("f", model.MaxDocumentBytes)}}
	index.Envs["dev"] = env
	if _, err := keys.EncryptIndex("store-1", "payments", index); !errors.Is(err, model.ErrDocumentTooLarge) {
		t.Fatalf("index: got %v, want ErrDocumentTooLarge", err)
	}

	id := testID(t)
	doc := model.NewSecretDocument("payments", "dev", id, time.Unix(0, 0))
	doc.Fields["big"] = model.FieldEntry{Value: strings.Repeat("x", model.MaxDocumentBytes+1)}
	if _, err := keys.EncryptSecret("store-1", "payments", doc); !errors.Is(err, model.ErrDocumentTooLarge) {
		t.Fatalf("secret: got %v, want ErrDocumentTooLarge", err)
	}
}
