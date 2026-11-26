package crypto

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

func testKeyRing(t *testing.T) *KeyRing {
	t.Helper()
	kr, err := Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return kr
}

func document(t *testing.T, project string, revision uint64) model.Document {
	t.Helper()
	doc := model.NewDocument(project)
	doc.Revision = revision
	secret := model.NewSecret(time.Unix(0, 0))
	secret.Fields["db-password"] = model.FieldEntry{Value: "s3cr3t-value"}
	doc.Secrets["main"] = secret
	return doc
}

func TestRoundTrip(t *testing.T) {
	kr := testKeyRing(t)
	doc := document(t, "payments", 3)

	rec, err := kr.Encrypt("store-1", "payments", doc)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if rec.Revision != 3 || rec.V != model.RecordVersion || rec.Alg != model.AlgTinkAES256GCM {
		t.Fatalf("unexpected record metadata: %+v", rec)
	}
	if len(rec.Ciphertext) == 0 {
		t.Fatal("empty ciphertext")
	}

	got, err := kr.Decrypt("store-1", "payments", rec)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got.Secrets["main"].Fields["db-password"].Value != "s3cr3t-value" {
		t.Fatalf("value mismatch: %+v", got.Secrets)
	}
}

func TestDecryptRejectsRebinding(t *testing.T) {
	kr := testKeyRing(t)
	rec, err := kr.Encrypt("store-1", "payments", document(t, "payments", 1))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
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
			_, err := kr.Decrypt(tt.storeID, tt.project, model.Record{
				V: rec.V, Alg: rec.Alg, Revision: tt.revision, Ciphertext: rec.Ciphertext,
			})
			if !errors.Is(err, ErrDecrypt) {
				t.Fatalf("got %v, want ErrDecrypt", err)
			}
		})
	}
}

func TestDecryptRejectsCorruptCiphertext(t *testing.T) {
	kr := testKeyRing(t)
	_, err := kr.Decrypt("store-1", "payments", model.Record{
		V: model.RecordVersion, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte("garbage"),
	})
	if !errors.Is(err, ErrDecrypt) {
		t.Fatalf("got %v, want ErrDecrypt", err)
	}
}

func TestDecryptRejectsUnknownRecordVersion(t *testing.T) {
	kr := testKeyRing(t)
	_, err := kr.Decrypt("store-1", "payments", model.Record{V: 99})
	if !errors.Is(err, model.ErrCorrupt) {
		t.Fatalf("got %v, want ErrCorrupt", err)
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
	rec, err := first.Encrypt("store-1", "payments", document(t, "payments", 1))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	second, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("second LoadOrCreate: %v", err)
	}
	if _, err := second.Decrypt("store-1", "payments", rec); err != nil {
		t.Fatalf("key did not survive reload: %v", err)
	}
}

func TestCopiedRecordCannotBeReboundToAnotherProject(t *testing.T) {
	ctx := context.Background()
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	keys := testKeyRing(t)
	storeID, err := st.StoreID(ctx)
	if err != nil {
		t.Fatalf("store id: %v", err)
	}
	rec, err := keys.Encrypt(storeID, "payments", document(t, "payments", 1))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if err := st.PutProject(ctx, "payments", rec, 0); err != nil {
		t.Fatalf("PutProject: %v", err)
	}

	// An attacker copies the stored bytes into another project.
	if err := st.PutProject(ctx, "billing", rec, 0); err != nil {
		t.Fatalf("PutProject copy: %v", err)
	}
	copied, err := st.GetProject(ctx, "billing")
	if err != nil {
		t.Fatalf("GetProject copy: %v", err)
	}
	if _, err := keys.Decrypt(storeID, "billing", copied); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("copied record decrypted under another project: %v", err)
	}
}

func TestEncryptRejectsOversizedDocument(t *testing.T) {
	keys := testKeyRing(t)
	doc := model.NewDocument("payments")
	secret := model.NewSecret(time.Unix(0, 0))
	secret.Fields["big"] = model.FieldEntry{Value: strings.Repeat("x", model.MaxDocumentBytes)}
	doc.Secrets["main"] = secret
	if _, err := keys.Encrypt("store-1", "payments", doc); !errors.Is(err, model.ErrDocumentTooLarge) {
		t.Fatalf("got %v, want ErrDocumentTooLarge", err)
	}
}
