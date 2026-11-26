package keyescrow

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
)

func testIdentity(t *testing.T) (*age.X25519Identity, string) {
	t.Helper()
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("GenerateX25519Identity: %v", err)
	}
	path := filepath.Join(t.TempDir(), "age.key")
	if err := os.WriteFile(path, []byte(identity.String()+"\n"), 0o600); err != nil {
		t.Fatalf("write identity: %v", err)
	}
	return identity, path
}

func TestWrapUnwrapBytes(t *testing.T) {
	identity, identityPath := testIdentity(t)
	keyset := []byte(`{"primary_key_id":1,"key":[]}`)
	ciphertext, fp, err := WrapBytes(keyset, identity.Recipient().String())
	if err != nil {
		t.Fatalf("WrapBytes: %v", err)
	}
	if !bytes.Contains(ciphertext, []byte("age-encryption.org")) {
		t.Fatal("ciphertext is not an age object")
	}
	plain, err := UnwrapBytes(ciphertext, identityPath, fp)
	if err != nil {
		t.Fatalf("UnwrapBytes: %v", err)
	}
	if !bytes.Equal(plain, keyset) {
		t.Fatal("plaintext mismatch")
	}
	if _, err := UnwrapBytes(ciphertext, identityPath, "0000000000000000000000000000000000000000000000000000000000000000"); err == nil {
		t.Fatal("wrong fingerprint must fail")
	}
	tampered := append([]byte(nil), ciphertext...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := UnwrapBytes(tampered, identityPath, fp); err == nil {
		t.Fatal("tampered ciphertext must fail")
	}

	other, otherPath := testIdentity(t)
	_ = other
	if _, err := UnwrapBytes(ciphertext, otherPath, fp); err == nil {
		t.Fatal("wrong identity must fail")
	}
	if _, _, err := WrapBytes(keyset, "not-an-age-key"); err == nil {
		t.Fatal("invalid recipient must fail")
	}
}

func TestWrapUnwrapFile(t *testing.T) {
	identity, identityPath := testIdentity(t)
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "master.key")
	if err := os.WriteFile(keyPath, []byte("keyset"), 0o600); err != nil {
		t.Fatalf("write keyset: %v", err)
	}
	agePath := filepath.Join(dir, "master.key.age")
	fp, err := WrapFile(keyPath, agePath, identity.Recipient().String())
	if err != nil {
		t.Fatalf("WrapFile: %v", err)
	}
	outPath := filepath.Join(dir, "restored.key")
	if err := UnwrapFile(agePath, identityPath, outPath, fp); err != nil {
		t.Fatalf("UnwrapFile: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil || string(raw) != "keyset" {
		t.Fatalf("key = %q, err = %v", raw, err)
	}
	if err := UnwrapFile(agePath, identityPath, outPath, fp); err == nil {
		t.Fatal("existing key-out must be refused")
	}
}
