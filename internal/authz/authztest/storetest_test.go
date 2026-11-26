package authztest

import (
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestMemoryStoreContract(t *testing.T) {
	Run(t, func(t *testing.T) authz.Store { return NewMemory() })
}
