package authn

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory  = 32 * 1024 // KiB
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

// DummyHash is a valid Argon2id hash for a password nobody knows. Login
// verification runs it for unknown usernames so timing does not reveal whether
// an account exists.
const DummyHash = "$argon2id$v=19$m=32768,t=3,p=2$/DIgzrgYH38fzBdOrEWCtg$hFi7RQBJnlpi69It31Q6vtfquggrk4t5ic+uA+RStlg"

// HashPassword returns an encoded Argon2id hash with a random salt.
func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches an encoded Argon2id hash.
// A malformed hash returns an error; a mismatch returns (false, nil).
func VerifyPassword(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, errors.New("invalid password hash")
	}
	memory, iterations, threads, err := parseParams(parts[3])
	if err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errors.New("invalid password salt")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errors.New("invalid password digest")
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func parseParams(raw string) (memory, iterations uint32, threads uint8, err error) {
	values := map[string]string{}
	for _, field := range strings.Split(raw, ",") {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			return 0, 0, 0, fmt.Errorf("invalid password parameters %q", raw)
		}
		values[key] = value
	}
	m, err := strconv.ParseUint(values["m"], 10, 32)
	if err != nil || m < 8*1024 || m > 256*1024 {
		return 0, 0, 0, errors.New("invalid password memory parameter")
	}
	t, err := strconv.ParseUint(values["t"], 10, 32)
	if err != nil || t < 1 || t > 10 {
		return 0, 0, 0, errors.New("invalid password time parameter")
	}
	p, err := strconv.ParseUint(values["p"], 10, 8)
	if err != nil || p < 1 || p > 8 {
		return 0, 0, 0, errors.New("invalid password parallelism parameter")
	}
	return uint32(m), uint32(t), uint8(p), nil
}

// ValidatePassword enforces the local password policy.
func ValidatePassword(password string) error {
	if len(password) < 12 {
		return errors.New("password must be at least 12 characters")
	}
	if len(password) > 1024 {
		return errors.New("password must be at most 1024 characters")
	}
	if strings.TrimSpace(password) == "" {
		return errors.New("password must not be blank")
	}
	return nil
}

// GenerateTemporaryPassword returns a one-time password for admin handover.
func GenerateTemporaryPassword() (string, error) {
	raw := make([]byte, 18)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate temporary password: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// IsCurrentPasswordHash reports whether encoded uses the current parameters,
// so a successful login could transparently rehash it in a later release.
func IsCurrentPasswordHash(encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		return false
	}
	memory, iterations, threads, err := parseParams(parts[3])
	return err == nil &&
		memory == argonMemory &&
		iterations == argonTime &&
		threads == argonThreads
}
