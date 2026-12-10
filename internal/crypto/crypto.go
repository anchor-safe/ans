// Package crypto owns the master key and all encryption of project indexes and secret records.
// Only the backend imports it; no other component receives key material.
package crypto

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tink-crypto/tink-go/v2/aead"
	"github.com/tink-crypto/tink-go/v2/insecurecleartextkeyset"
	"github.com/tink-crypto/tink-go/v2/keyset"
	"github.com/tink-crypto/tink-go/v2/tink"

	"github.com/anchor-safe/ans/internal/model"
)

var (
	// ErrKeyPermissions is returned when the keyset file is readable by group or
	// others.
	ErrKeyPermissions = errors.New("key file permissions are too open")
	// ErrDecrypt is returned when a ciphertext cannot be decrypted, for example
	// because the store, project, revision or key changed.
	ErrDecrypt = errors.New("decryption failed")
)

// KeyRing holds the loaded Tink keyset and its AEAD primitive.
type KeyRing struct {
	path string
	aead tink.AEAD
}

// LoadOrCreate loads the keyset at path, generating it with mode 0600 when the
// file does not exist yet.
func LoadOrCreate(path string) (*KeyRing, error) {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return Load(path)
	case errors.Is(err, os.ErrNotExist):
		return Create(path)
	default:
		return nil, fmt.Errorf("stat key file: %w", err)
	}
}

// Create generates a new keyset at path. If another process won the race, the
// existing keyset is loaded instead of overwriting it.
func Create(path string) (*KeyRing, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create key directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return Load(path)
	}
	if err != nil {
		return nil, fmt.Errorf("create key file: %w", err)
	}
	handle, err := keyset.NewHandle(aead.AES256GCMKeyTemplate())
	if err == nil {
		err = insecurecleartextkeyset.Write(handle, keyset.NewBinaryWriter(f))
	}
	if err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("write key file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("close key file: %w", err)
	}
	return newKeyRing(path, handle)
}

// Load reads an existing keyset and refuses files with loose permissions.
func Load(path string) (*KeyRing, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat key file: %w", err)
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		return nil, fmt.Errorf("%w: %s has mode %04o, want 0600", ErrKeyPermissions, path, mode)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open key file: %w", err)
	}
	defer f.Close()
	handle, err := insecurecleartextkeyset.Read(keyset.NewBinaryReader(f))
	if err != nil {
		return nil, fmt.Errorf("read key file: %w", err)
	}
	return newKeyRing(path, handle)
}

func newKeyRing(path string, handle *keyset.Handle) (*KeyRing, error) {
	primitive, err := aead.New(handle)
	if err != nil {
		return nil, fmt.Errorf("init aead: %w", err)
	}
	return &KeyRing{path: path, aead: primitive}, nil
}

// Path reports where the keyset is stored.
func (k *KeyRing) Path() string { return k.path }

// EncryptIndex serializes an index and encrypts it with the typed index AAD.
func (k *KeyRing) EncryptIndex(storeID, project string, index model.Index) (model.Record, error) {
	plaintext, err := index.Marshal()
	if err != nil {
		return model.Record{}, err
	}
	ciphertext, err := k.aead.Encrypt(plaintext, model.AADIndex(storeID, project, index.Revision))
	if err != nil {
		return model.Record{}, fmt.Errorf("encrypt index: %w", err)
	}
	return model.Record{
		V:          model.RecordVersion,
		Alg:        model.AlgTinkAES256GCM,
		Revision:   index.Revision,
		Ciphertext: ciphertext,
	}, nil
}

// DecryptIndex authenticates and decodes a stored project index.
func (k *KeyRing) DecryptIndex(storeID, project string, rec model.Record) (model.Index, error) {
	if rec.V != model.RecordVersion {
		return model.Index{}, fmt.Errorf("%w: unsupported record version %d", model.ErrCorrupt, rec.V)
	}
	plaintext, err := k.aead.Decrypt(rec.Ciphertext, model.AADIndex(storeID, project, rec.Revision))
	if err != nil {
		return model.Index{}, fmt.Errorf("%w: %v", ErrDecrypt, err)
	}
	index, err := model.ParseIndex(plaintext)
	if err != nil {
		return model.Index{}, err
	}
	if err := index.Validate(project, rec.Revision); err != nil {
		return model.Index{}, err
	}
	return index, nil
}

// EncryptSecret serializes a secret document and encrypts it with the typed secret AAD.
func (k *KeyRing) EncryptSecret(storeID, project string, doc model.SecretDocument) (model.Record, error) {
	plaintext, err := doc.Marshal()
	if err != nil {
		return model.Record{}, err
	}
	if !model.ValidEnv(doc.Env) {
		return model.Record{}, fmt.Errorf("%w: environment %q", model.ErrInvalidEnv, doc.Env)
	}
	ciphertext, err := k.aead.Encrypt(plaintext, model.AADSecret(storeID, project, doc.Env, doc.ID, doc.Revision))
	if err != nil {
		return model.Record{}, fmt.Errorf("encrypt secret: %w", err)
	}
	return model.Record{
		V:          model.RecordVersion,
		Alg:        model.AlgTinkAES256GCM,
		Revision:   doc.Revision,
		Ciphertext: ciphertext,
	}, nil
}

// DecryptSecret authenticates and decodes a stored secret document.
func (k *KeyRing) DecryptSecret(storeID, project, env, id string, rec model.Record) (model.SecretDocument, error) {
	if rec.V != model.RecordVersion {
		return model.SecretDocument{}, fmt.Errorf("%w: unsupported record version %d", model.ErrCorrupt, rec.V)
	}
	plaintext, err := k.aead.Decrypt(rec.Ciphertext, model.AADSecret(storeID, project, env, id, rec.Revision))
	if err != nil {
		return model.SecretDocument{}, fmt.Errorf("%w: %v", ErrDecrypt, err)
	}
	doc, err := model.ParseSecretDocument(plaintext)
	if err != nil {
		return model.SecretDocument{}, err
	}
	if err := doc.Validate(project, env, id, rec.Revision); err != nil {
		return model.SecretDocument{}, err
	}
	return doc, nil
}
