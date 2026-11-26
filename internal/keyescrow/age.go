// Package keyescrow wraps the keyset with age and uploads it to a separate
// S3-compatible destination. The server only needs the public recipient; the
// private identity is used only by offline restore.
package keyescrow

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"filippo.io/age"
)

// ParseRecipient accepts one age X25519 recipient.
func ParseRecipient(raw string) (age.Recipient, error) {
	recipient, err := age.ParseX25519Recipient(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("parse age recipient: %w", err)
	}
	return recipient, nil
}

// WrapBytes encrypts the keyset to the recipient and returns the ciphertext
// and the plaintext SHA-256 fingerprint used by data backups.
func WrapBytes(keyset []byte, recipient string) ([]byte, string, error) {
	if len(keyset) == 0 {
		return nil, "", errors.New("keyset is empty")
	}
	parsed, err := ParseRecipient(recipient)
	if err != nil {
		return nil, "", err
	}
	var out bytes.Buffer
	writer, err := age.Encrypt(&out, parsed)
	if err != nil {
		return nil, "", fmt.Errorf("age encrypt: %w", err)
	}
	if _, err := writer.Write(keyset); err != nil {
		_ = writer.Close()
		return nil, "", fmt.Errorf("age write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("age close: %w", err)
	}
	return out.Bytes(), fingerprint(keyset), nil
}

// UnwrapBytes decrypts an escrow object with the supplied identity file and
// verifies the plaintext fingerprint.
func UnwrapBytes(ciphertext []byte, identityPath, expectedFingerprint string) ([]byte, error) {
	rawIdentity, err := os.ReadFile(identityPath)
	if err != nil {
		return nil, fmt.Errorf("read age identity: %w", err)
	}
	identities, err := age.ParseIdentities(bytes.NewReader(rawIdentity))
	if err != nil {
		return nil, fmt.Errorf("parse age identity: %w", err)
	}
	if len(identities) == 0 {
		return nil, errors.New("age identity file is empty")
	}
	reader, err := age.Decrypt(bytes.NewReader(ciphertext), identities...)
	if err != nil {
		return nil, fmt.Errorf("age decrypt: %w", err)
	}
	plain, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read age plaintext: %w", err)
	}
	if expectedFingerprint != "" && fingerprint(plain) != expectedFingerprint {
		return nil, errors.New("keyset fingerprint does not match escrow manifest")
	}
	return plain, nil
}

// WrapFile writes an age-encrypted copy of keyPath to outPath. It refuses to
// overwrite an existing output.
func WrapFile(keyPath, outPath, recipient string) (string, error) {
	keyset, err := os.ReadFile(keyPath)
	if err != nil {
		return "", fmt.Errorf("read keyset: %w", err)
	}
	ciphertext, fp, err := WrapBytes(keyset, recipient)
	if err != nil {
		return "", err
	}
	if err := writeNew(outPath, ciphertext); err != nil {
		return "", err
	}
	return fp, nil
}

// UnwrapFile decrypts agePath to a new 0600 outPath and verifies the plaintext
// fingerprint.
func UnwrapFile(agePath, identityPath, outPath, expectedFingerprint string) error {
	ciphertext, err := os.ReadFile(agePath)
	if err != nil {
		return fmt.Errorf("read escrow object: %w", err)
	}
	plain, err := UnwrapBytes(ciphertext, identityPath, expectedFingerprint)
	if err != nil {
		return err
	}
	if err := writeNew(outPath, plain); err != nil {
		return err
	}
	return nil
}

func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func fingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
