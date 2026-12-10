package crypto

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/tink-crypto/tink-go/v2/aead"
	"github.com/tink-crypto/tink-go/v2/insecurecleartextkeyset"
	"github.com/tink-crypto/tink-go/v2/keyset"
)

// GenerateKeyset returns a new AES-256-GCM Tink keyset in the same cleartext
// binary format used by the master key file. Callers own the bytes and must
// keep them out of logs and disk unless they wrap them first.
func GenerateKeyset() ([]byte, error) {
	handle, err := keyset.NewHandle(aead.AES256GCMKeyTemplate())
	if err != nil {
		return nil, fmt.Errorf("generate keyset: %w", err)
	}
	var out bytes.Buffer
	if err := insecurecleartextkeyset.Write(handle, keyset.NewBinaryWriter(&out)); err != nil {
		return nil, fmt.Errorf("write keyset: %w", err)
	}
	return out.Bytes(), nil
}

// InspectKeyset validates raw as an AEAD Tink keyset and returns its primary
// key ID and every key ID. It never returns key material.
func InspectKeyset(raw []byte) (uint32, []uint32, error) {
	if len(raw) == 0 {
		return 0, nil, errors.New("keyset is empty")
	}
	handle, err := insecurecleartextkeyset.Read(keyset.NewBinaryReader(bytes.NewReader(raw)))
	if err != nil {
		return 0, nil, fmt.Errorf("read keyset: %w", err)
	}
	if _, err := aead.New(handle); err != nil {
		return 0, nil, fmt.Errorf("keyset is not an AEAD keyset: %w", err)
	}
	info := handle.KeysetInfo()
	ids := make([]uint32, 0, len(info.GetKeyInfo()))
	for _, key := range info.GetKeyInfo() {
		ids = append(ids, key.GetKeyId())
	}
	if len(ids) == 0 {
		return 0, nil, errors.New("keyset has no keys")
	}
	return info.GetPrimaryKeyId(), ids, nil
}
