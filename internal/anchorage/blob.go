package anchorage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	blobFormat    = "ans-anchorage-1"
	kdfArgon2id   = "argon2id"
	kdfKeyLength  = 32
	saltLength    = 16
	nonceLength   = 12
	minPassphrase = 12
)

// ErrPassphrase is returned when a passphrase cannot open the keyset.
var ErrPassphrase = errors.New("invalid passphrase")

// KDFParams are stored with the envelope so a future default change can still
// open an older blob.
type KDFParams struct {
	Algorithm string `json:"algorithm"`
	Time      uint32 `json:"time"`
	Memory    uint32 `json:"memory"`
	Threads   uint8  `json:"threads"`
}

// DefaultKDF is the production Argon2id cost.
func DefaultKDF() KDFParams {
	return KDFParams{Algorithm: kdfArgon2id, Time: 3, Memory: 64 * 1024, Threads: 4}
}

func (p KDFParams) validate() error {
	if p.Algorithm != kdfArgon2id {
		return fmt.Errorf("unsupported kdf %q", p.Algorithm)
	}
	if p.Time < 1 || p.Time > 10 {
		return fmt.Errorf("kdf time %d is outside 1..10", p.Time)
	}
	if p.Memory < 8*1024 || p.Memory > 256*1024 {
		return fmt.Errorf("kdf memory %d is outside 8 MiB..256 MiB", p.Memory)
	}
	if p.Threads < 1 || p.Threads > 16 {
		return fmt.Errorf("kdf threads %d is outside 1..16", p.Threads)
	}
	return nil
}

type envelope struct {
	Format     string    `json:"format"`
	Version    uint64    `json:"version"`
	KDF        KDFParams `json:"kdf"`
	Salt       []byte    `json:"salt"`
	Nonce      []byte    `json:"nonce"`
	Ciphertext []byte    `json:"ciphertext"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// sealedKeyset is the decrypted envelope plus the values needed to re-seal it
// without the passphrase.
type sealedKeyset struct {
	Keyset  []byte
	KEK     []byte
	Params  KDFParams
	Salt    []byte
	Version uint64
	Updated time.Time
}

func validatePassphrase(passphrase string) error {
	if utf8.RuneCountInString(strings.TrimSpace(passphrase)) < minPassphrase {
		return fmt.Errorf("passphrase must be at least %d characters", minPassphrase)
	}
	return nil
}

// sealNew encrypts keyset under a fresh salt derived from passphrase.
func sealNew(keyset []byte, passphrase string, params KDFParams, version uint64, now time.Time) ([]byte, []byte, []byte, error) {
	if err := validatePassphrase(passphrase); err != nil {
		return nil, nil, nil, err
	}
	if err := params.validate(); err != nil {
		return nil, nil, nil, err
	}
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, nil, fmt.Errorf("generate salt: %w", err)
	}
	kek := deriveKEK(passphrase, salt, params)
	raw, err := sealWithKEK(keyset, kek, params, salt, version, now)
	if err != nil {
		return nil, nil, nil, err
	}
	return raw, kek, salt, nil
}

// sealWithKEK re-encrypts keyset with an existing KEK and salt. Only the nonce
// is fresh, so the passphrase stays valid after rotation.
func sealWithKEK(keyset, kek []byte, params KDFParams, salt []byte, version uint64, now time.Time) ([]byte, error) {
	if len(kek) != kdfKeyLength {
		return nil, errors.New("keyset encryption key is invalid")
	}
	if len(salt) != saltLength {
		return nil, errors.New("salt is invalid")
	}
	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	ct := gcm.Seal(nil, nonce, keyset, []byte(blobFormat))
	env := envelope{
		Format:     blobFormat,
		Version:    version,
		KDF:        params,
		Salt:       append([]byte(nil), salt...),
		Nonce:      nonce,
		Ciphertext: ct,
		UpdatedAt:  now.UTC(),
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("encode envelope: %w", err)
	}
	return raw, nil
}

// openEnvelope decrypts raw with passphrase and keeps the KEK for re-sealing.
func openEnvelope(raw []byte, passphrase string) (sealedKeyset, error) {
	env, err := decodeEnvelope(raw)
	if err != nil {
		return sealedKeyset{}, err
	}
	if err := validatePassphrase(passphrase); err != nil {
		// A short passphrase cannot have produced this envelope; keep the
		// external error identical to a wrong passphrase.
		return sealedKeyset{}, ErrPassphrase
	}
	if err := env.KDF.validate(); err != nil {
		return sealedKeyset{}, err
	}
	if len(env.Salt) != saltLength || len(env.Nonce) != nonceLength {
		return sealedKeyset{}, errors.New("envelope salt or nonce is invalid")
	}
	kek := deriveKEK(passphrase, env.Salt, env.KDF)
	block, err := aes.NewCipher(kek)
	if err != nil {
		return sealedKeyset{}, fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return sealedKeyset{}, fmt.Errorf("init gcm: %w", err)
	}
	plain, err := gcm.Open(nil, env.Nonce, env.Ciphertext, []byte(blobFormat))
	if err != nil {
		return sealedKeyset{}, ErrPassphrase
	}
	return sealedKeyset{
		Keyset:  plain,
		KEK:     kek,
		Params:  env.KDF,
		Salt:    env.Salt,
		Version: env.Version,
		Updated: env.UpdatedAt,
	}, nil
}

// openEnvelopeWithKEK decrypts an envelope with an already derived KEK. It is
// used by a running replica to pick up a rotation written by a peer.
func openEnvelopeWithKEK(raw, kek []byte) (sealedKeyset, error) {
	env, err := decodeEnvelope(raw)
	if err != nil {
		return sealedKeyset{}, err
	}
	if len(kek) != kdfKeyLength {
		return sealedKeyset{}, errors.New("keyset encryption key is invalid")
	}
	if len(env.Salt) != saltLength || len(env.Nonce) != nonceLength {
		return sealedKeyset{}, errors.New("envelope salt or nonce is invalid")
	}
	block, err := aes.NewCipher(kek)
	if err != nil {
		return sealedKeyset{}, fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return sealedKeyset{}, fmt.Errorf("init gcm: %w", err)
	}
	plain, err := gcm.Open(nil, env.Nonce, env.Ciphertext, []byte(blobFormat))
	if err != nil {
		return sealedKeyset{}, errors.New("envelope does not open with this key")
	}
	return sealedKeyset{
		Keyset:  plain,
		KEK:     append([]byte(nil), kek...),
		Params:  env.KDF,
		Salt:    env.Salt,
		Version: env.Version,
		Updated: env.UpdatedAt,
	}, nil
}

// ValidateEnvelope checks that raw is a well-formed anchorage envelope without
// decrypting it.
func ValidateEnvelope(raw []byte) error {
	_, _, err := inspectEnvelope(raw)
	return err
}

// inspectEnvelope reads metadata without decrypting.
func inspectEnvelope(raw []byte) (uint64, time.Time, error) {
	env, err := decodeEnvelope(raw)
	if err != nil {
		return 0, time.Time{}, err
	}
	return env.Version, env.UpdatedAt, nil
}

func decodeEnvelope(raw []byte) (envelope, error) {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return envelope{}, fmt.Errorf("decode envelope: %w", err)
	}
	if env.Format != blobFormat {
		return envelope{}, fmt.Errorf("unsupported envelope format %q", env.Format)
	}
	if env.Version == 0 {
		return envelope{}, errors.New("envelope version is missing")
	}
	return env, nil
}

func deriveKEK(passphrase string, salt []byte, params KDFParams) []byte {
	return argon2.IDKey([]byte(passphrase), salt, params.Time, params.Memory, params.Threads, kdfKeyLength)
}

// wipe zeroes key material in place on a best-effort basis.
func wipe(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

func equalToken(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
