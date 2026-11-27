package api

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type blockingAudit struct {
	*storetest.Memory
	mu      sync.Mutex
	active  int
	max     int
	release chan struct{}
}

func (b *blockingAudit) AppendAudit(ctx context.Context, events []audit.Event, retention audit.Retention) error {
	b.mu.Lock()
	b.active++
	if b.active > b.max {
		b.max = b.active
	}
	b.mu.Unlock()
	select {
	case <-b.release:
	case <-ctx.Done():
	}
	b.mu.Lock()
	b.active--
	b.mu.Unlock()
	return b.Memory.AppendAudit(ctx, events, retention)
}

func (b *blockingAudit) maxActive() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.max
}

func (b *blockingAudit) currentActive() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.active
}

func TestDenyAuditConcurrencyBounded(t *testing.T) {
	memory := storetest.NewMemory()
	blocking := &blockingAudit{Memory: memory, release: make(chan struct{})}
	server, err := New(Options{
		Store:      memory,
		AuditLog:   blocking,
		Identities: memory,
		Token:      "audit-queue-token-0123456789",
		Audit:      audit.New(io.Discard),
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for i := 0; i < maxConcurrentDenyAudit*4; i++ {
		server.emit(context.Background(), audit.Event{Op: "deny", Decision: "deny"})
	}
	deadline := time.Now().Add(5 * time.Second)
	for blocking.currentActive() < maxConcurrentDenyAudit && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := blocking.maxActive(); got != maxConcurrentDenyAudit {
		t.Fatalf("max concurrent audit appends = %d, want %d", got, maxConcurrentDenyAudit)
	}
	close(blocking.release)
	for blocking.currentActive() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := blocking.currentActive(); got != 0 {
		t.Fatalf("audit appends still active = %d", got)
	}
	if got := blocking.maxActive(); got > maxConcurrentDenyAudit {
		t.Fatalf("max concurrent audit appends exceeded bound: %d", got)
	}
}
