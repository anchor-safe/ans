package anchorage

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/crypto"
)

func testKDF() KDFParams {
	return KDFParams{Algorithm: kdfArgon2id, Time: 1, Memory: 8 * 1024, Threads: 1}
}

func testKeyset(t *testing.T) []byte {
	t.Helper()
	raw, err := crypto.GenerateKeyset()
	if err != nil {
		t.Fatalf("GenerateKeyset: %v", err)
	}
	return raw
}

func TestSealOpenRoundTrip(t *testing.T) {
	keyset := testKeyset(t)
	raw, kek, _, err := sealNew(keyset, "correct horse battery staple", testKDF(), 3, time.Unix(10, 0).UTC())
	if err != nil {
		t.Fatalf("sealNew: %v", err)
	}
	if len(kek) != kdfKeyLength {
		t.Fatalf("kek length = %d", len(kek))
	}
	if bytes.Contains(raw, keyset) {
		t.Fatal("envelope contains the plaintext keyset")
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if env.Format != blobFormat || env.Version != 3 || env.KDF != testKDF() {
		t.Fatalf("envelope = %+v", env)
	}
	sealed, err := openEnvelope(raw, "correct horse battery staple")
	if err != nil {
		t.Fatalf("openEnvelope: %v", err)
	}
	if !bytes.Equal(sealed.Keyset, keyset) {
		t.Fatal("round trip changed the keyset")
	}
	if sealed.Version != 3 || !bytes.Equal(sealed.KEK, kek) {
		t.Fatalf("sealed = %+v", sealed)
	}
}

func TestOpenRejectsWrongPassphrase(t *testing.T) {
	raw, _, _, err := sealNew(testKeyset(t), "correct horse battery staple", testKDF(), 1, time.Now())
	if err != nil {
		t.Fatalf("sealNew: %v", err)
	}
	if _, err := openEnvelope(raw, "correct horse battery stapler"); !errors.Is(err, ErrPassphrase) {
		t.Fatalf("err = %v, want ErrPassphrase", err)
	}
	if _, err := openEnvelope(raw, "short"); !errors.Is(err, ErrPassphrase) {
		t.Fatalf("short passphrase err = %v, want ErrPassphrase", err)
	}
}

func TestOpenRejectsTamperedEnvelope(t *testing.T) {
	raw, _, _, err := sealNew(testKeyset(t), "correct horse battery staple", testKDF(), 1, time.Now())
	if err != nil {
		t.Fatalf("sealNew: %v", err)
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	env.Ciphertext[0] ^= 0xff
	tampered, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if _, err := openEnvelope(tampered, "correct horse battery staple"); !errors.Is(err, ErrPassphrase) {
		t.Fatalf("err = %v, want ErrPassphrase", err)
	}
}

func TestSealRejectsWeakPassphrase(t *testing.T) {
	if _, _, _, err := sealNew(testKeyset(t), "short", testKDF(), 1, time.Now()); err == nil {
		t.Fatal("short passphrase was accepted")
	}
}

func TestKDFBounds(t *testing.T) {
	for _, params := range []KDFParams{
		{Algorithm: "scrypt", Time: 1, Memory: 8 * 1024, Threads: 1},
		{Algorithm: kdfArgon2id, Time: 0, Memory: 8 * 1024, Threads: 1},
		{Algorithm: kdfArgon2id, Time: 1, Memory: 1024, Threads: 1},
		{Algorithm: kdfArgon2id, Time: 1, Memory: 8 * 1024, Threads: 0},
		{Algorithm: kdfArgon2id, Time: 1, Memory: 8 * 1024, Threads: 99},
	} {
		if err := params.validate(); err == nil {
			t.Fatalf("params %+v were accepted", params)
		}
	}
}

func TestInspectEnvelopeRejectsUnknownFormat(t *testing.T) {
	raw, err := json.Marshal(envelope{Format: "other", Version: 1})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, _, err := inspectEnvelope(raw); err == nil {
		t.Fatal("unknown format was accepted")
	}
}
