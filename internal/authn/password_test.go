package authn_test

import (
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authn"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := authn.HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("hash = %q", hash)
	}
	ok, err := authn.VerifyPassword(hash, "correct-horse-battery")
	if err != nil || !ok {
		t.Fatalf("verify = %v, %v", ok, err)
	}
	ok, err = authn.VerifyPassword(hash, "wrong-password")
	if err != nil || ok {
		t.Fatalf("wrong verify = %v, %v", ok, err)
	}
	ok, err = authn.VerifyPassword(authn.DummyHash, "anything")
	if err != nil || ok {
		t.Fatalf("dummy verify = %v, %v", ok, err)
	}
	if _, err := authn.VerifyPassword("not-a-hash", "x"); err == nil {
		t.Fatal("malformed hash was accepted")
	}
}

func TestPasswordPolicy(t *testing.T) {
	for _, password := range []string{"short", "            ", strings.Repeat("a", 1025)} {
		if err := authn.ValidatePassword(password); err == nil {
			t.Fatalf("password %q was accepted", password)
		}
	}
	if err := authn.ValidatePassword("long-enough-password"); err != nil {
		t.Fatalf("valid password: %v", err)
	}
}

func TestTemporaryPassword(t *testing.T) {
	first, err := authn.GenerateTemporaryPassword()
	if err != nil {
		t.Fatalf("GenerateTemporaryPassword: %v", err)
	}
	second, err := authn.GenerateTemporaryPassword()
	if err != nil {
		t.Fatalf("GenerateTemporaryPassword: %v", err)
	}
	if len(first) < 20 || first == second {
		t.Fatalf("temporary passwords = %q, %q", first, second)
	}
}

func TestUserLockout(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	var user authn.User
	for i := 0; i < 4; i++ {
		user.RegisterFailure(now, 5, time.Minute)
	}
	if user.Locked(now) {
		t.Fatal("locked before threshold")
	}
	user.RegisterFailure(now, 5, time.Minute)
	if !user.Locked(now) {
		t.Fatal("not locked at threshold")
	}
	if user.Locked(now.Add(2 * time.Minute)) {
		t.Fatal("still locked after window")
	}
	user.RegisterSuccess(now)
	if user.FailedAttempts != 0 || user.LockedUntil != nil || user.LastLoginAt == nil {
		t.Fatalf("success state = %+v", user)
	}
}

func TestUsernameNormalization(t *testing.T) {
	if got := authn.NormalizeUsername(" Alice.Admin "); got != "alice.admin" {
		t.Fatalf("normalize = %q", got)
	}
	for _, name := range []string{"", "ab", "bad name", "bad/name", "-leading"} {
		if err := authn.ValidateUsername(name); err == nil {
			t.Fatalf("username %q was accepted", name)
		}
	}
	if err := authn.ValidateUsername("alice@example.com"); err != nil {
		t.Fatalf("email username: %v", err)
	}
}
