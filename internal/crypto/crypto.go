// Package crypto owns the master key and all encryption of project indexes and secret records.
// Only the backend imports it; no other component receives key material.
package crypto

import (
	"encoding/binary"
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
	path   string
	handle *keyset.Handle
	aead   tink.AEAD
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
	return &KeyRing{path: path, handle: handle, aead: primitive}, nil
}

// Path reports where the keyset is stored.
func (k *KeyRing) Path() string { return k.path }

// CiphertextKeyID returns the Tink key ID from a Tink AEAD ciphertext. It is
// used only for offline preflight checks before retiring a key.
func CiphertextKeyID(ciphertext []byte) (uint32, bool) {
	if len(ciphertext) < 5 || ciphertext[0] != 0x01 {
		return 0, false
	}
	return binary.BigEndian.Uint32(ciphertext[1:5]), true
}

// KeyIDs returns every key ID in the loaded keyset, including old keys kept
// for decryption.
func (k *KeyRing) KeyIDs() []uint32 {
	if k.handle == nil {
		return nil
	}
	info := k.handle.KeysetInfo()
	ids := make([]uint32, 0, len(info.GetKeyInfo()))
	for _, key := range info.GetKeyInfo() {
		ids = append(ids, key.GetKeyId())
	}
	return ids
}

// PrimaryKeyID returns the key used for new ciphertext.
func (k *KeyRing) PrimaryKeyID() uint32 {
	if k.handle == nil {
		return 0
	}
	return k.handle.KeysetInfo().GetPrimaryKeyId()
}

// KeyIDsFromFile loads a keyset file and returns its key IDs without exposing
// key material.
func KeyIDsFromFile(path string) ([]uint32, error) {
	ring, err := Load(path)
	if err != nil {
		return nil, err
	}
	return ring.KeyIDs(), nil
}

// RotateFile adds a fresh AES-256-GCM key to the keyset at input, makes it the
// primary, and atomically writes the resulting keyset to output. Existing keys
// stay available for decryption. When output is empty or equals input, the
// input file is replaced atomically.
func RotateFile(input, output string) (oldPrimary, newPrimary uint32, err error) {
	if output == "" {
		output = input
	}
	ring, err := Load(input)
	if err != nil {
		return 0, 0, err
	}
	oldPrimary = ring.PrimaryKeyID()
	manager := keyset.NewManagerFromHandle(ring.handle)
	newPrimary, err = manager.Add(aead.AES256GCMKeyTemplate())
	if err != nil {
		return 0, 0, fmt.Errorf("add keyset key: %w", err)
	}
	if err := manager.SetPrimary(newPrimary); err != nil {
		return 0, 0, fmt.Errorf("set primary key: %w", err)
	}
	handle, err := manager.Handle()
	if err != nil {
		return 0, 0, fmt.Errorf("build keyset: %w", err)
	}
	if err := writeKeysetAtomic(output, handle); err != nil {
		return 0, 0, err
	}
	return oldPrimary, newPrimary, nil
}

func writeKeysetAtomic(path string, handle *keyset.Handle) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create key directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".master.key.*")
	if err != nil {
		return fmt.Errorf("create temporary keyset: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temporary keyset: %w", err)
	}
	if err := insecurecleartextkeyset.Write(handle, keyset.NewBinaryWriter(tmp)); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary keyset: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary keyset: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary keyset: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace keyset: %w", err)
	}
	return nil
}

// RetireKey removes a non-primary key from the keyset at path and writes the
// result atomically. The caller must have confirmed no live or backup data
// still requires the key.
func RetireKey(path string, keyID uint32) error {
	ring, err := Load(path)
	if err != nil {
		return err
	}
	if keyID == ring.PrimaryKeyID() {
		return errors.New("refusing to retire the primary key")
	}
	manager := keyset.NewManagerFromHandle(ring.handle)
	if err := manager.Delete(keyID); err != nil {
		return fmt.Errorf("retire key %d: %w", keyID, err)
	}
	handle, err := manager.Handle()
	if err != nil {
		return fmt.Errorf("build keyset: %w", err)
	}
	return writeKeysetAtomic(path, handle)
}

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
