package keyescrow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/anchor-safe/ans/internal/backup"
)

var (
	// ErrDisabled is returned when key escrow is not configured.
	ErrDisabled = errors.New("key escrow is disabled")
	// ErrBusy is returned when an escrow run is already active.
	ErrBusy = errors.New("key escrow is already running")
)

// StoreIDFunc returns the current store identity.
type StoreIDFunc func(context.Context) (string, error)

// ServiceOptions configures escrow uploads.
type ServiceOptions struct {
	Enabled   bool
	Objects   backup.ObjectStore
	KeyFile   string
	Recipient string
	Prefix    string
	StoreID   StoreIDFunc
	Timeout   time.Duration
	Now       func() time.Time
	Logger    *slog.Logger
}

// RunStatus is the outcome of one escrow attempt.
type RunStatus struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OK         bool      `json:"ok"`
	Skipped    bool      `json:"skipped,omitempty"`
	Error      string    `json:"error,omitempty"`
	StoreID    string    `json:"store_id,omitempty"`
	ObjectKey  string    `json:"object_key,omitempty"`
	Size       int64     `json:"size,omitempty"`
	SHA256     string    `json:"sha256,omitempty"`
	KeySHA256  string    `json:"key_sha256,omitempty"`
}

// Status is the admin-visible escrow state.
type Status struct {
	Enabled   bool       `json:"enabled"`
	Recipient string     `json:"recipient,omitempty"`
	Prefix    string     `json:"prefix,omitempty"`
	Running   bool       `json:"running"`
	Last      *RunStatus `json:"last,omitempty"`
}

// Service wraps the keyset and uploads it to a separate S3 destination.
type Service struct {
	opts ServiceOptions
	now  func() time.Time

	mu        sync.Mutex
	running   bool
	runCancel context.CancelFunc
	last      *RunStatus
	wg        sync.WaitGroup
}

// NewService returns an escrow service. Disabled services report status but
// refuse Run/Start.
func NewService(opts ServiceOptions) *Service {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	opts.Logger = logger
	return &Service{opts: opts, now: now}
}

// Status returns a copy safe for JSON.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := Status{
		Enabled:   s.opts.Enabled,
		Recipient: s.opts.Recipient,
		Prefix:    s.opts.Prefix,
		Running:   s.running,
	}
	if s.last != nil {
		copy := *s.last
		status.Last = &copy
	}
	return status
}

// Run performs one escrow synchronously.
func (s *Service) Run(ctx context.Context) (*RunStatus, error) {
	if err := s.reserve(); err != nil {
		return nil, err
	}
	return s.run(ctx)
}

// Start runs one escrow asynchronously.
func (s *Service) Start(ctx context.Context) error {
	if err := s.reserve(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.opts.Timeout)
	s.mu.Lock()
	s.runCancel = cancel
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			cancel()
			s.mu.Lock()
			s.runCancel = nil
			s.mu.Unlock()
		}()
		_, _ = s.run(ctx)
	}()
	return nil
}

// Wait blocks until an in-flight escrow run finishes or ctx expires.
func (s *Service) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}

// Close cancels a running escrow and waits for it within ctx.
func (s *Service) Close(ctx context.Context) error {
	s.mu.Lock()
	cancel := s.runCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return s.Wait(ctx)
}

func (s *Service) reserve() error {
	if !s.opts.Enabled || s.opts.Objects == nil || s.opts.StoreID == nil {
		return ErrDisabled
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return ErrBusy
	}
	s.running = true
	return nil
}

func (s *Service) run(ctx context.Context) (*RunStatus, error) {
	status := &RunStatus{StartedAt: s.now().UTC()}
	finish := func(err error) (*RunStatus, error) {
		status.FinishedAt = s.now().UTC()
		status.OK = err == nil
		if err != nil {
			status.Error = err.Error()
			s.opts.Logger.Error("key escrow failed", "error", err)
		} else if status.Skipped {
			s.opts.Logger.Info("key escrow already current", "store", status.StoreID)
		} else {
			s.opts.Logger.Info("key escrow uploaded", "store", status.StoreID, "object", status.ObjectKey)
		}
		s.mu.Lock()
		s.running = false
		s.last = status
		s.mu.Unlock()
		return status, err
	}

	storeID, err := s.opts.StoreID(ctx)
	if err != nil {
		return finish(fmt.Errorf("store id: %w", err))
	}
	status.StoreID = storeID
	keyBytes, err := os.ReadFile(s.opts.KeyFile)
	if err != nil {
		return finish(fmt.Errorf("read keyset: %w", err))
	}
	keyFingerprint := fingerprint(keyBytes)
	objectKey := ObjectKey(s.opts.Prefix, storeID)
	manifestKey := ManifestKey(s.opts.Prefix, storeID)
	status.ObjectKey = objectKey
	status.KeySHA256 = keyFingerprint

	if existing, ok := s.currentManifest(ctx, manifestKey); ok && existing.KeySHA256 == keyFingerprint {
		status.Skipped = true
		return finish(nil)
	}

	ciphertext, wrappedFingerprint, err := WrapBytes(keyBytes, s.opts.Recipient)
	if err != nil {
		return finish(err)
	}
	if wrappedFingerprint != keyFingerprint {
		return finish(errors.New("keyset fingerprint changed during escrow"))
	}
	manifest := Manifest{
		FormatVersion: FormatVersion,
		AgeFormat:     AgeFormat,
		CreatedAt:     s.now().UTC(),
		StoreID:       storeID,
		Recipient:     s.opts.Recipient,
		ObjectKey:     objectKey,
		Size:          int64(len(ciphertext)),
		SHA256:        fingerprint(ciphertext),
		KeySHA256:     keyFingerprint,
	}
	manifestRaw, err := manifest.Bytes()
	if err != nil {
		return finish(err)
	}
	if err := s.opts.Objects.Put(ctx, objectKey, bytes.NewReader(ciphertext), int64(len(ciphertext)), "application/octet-stream"); err != nil {
		return finish(err)
	}
	if err := s.opts.Objects.Put(ctx, manifestKey, bytes.NewReader(manifestRaw), int64(len(manifestRaw)), "application/json"); err != nil {
		return finish(err)
	}
	status.Size = int64(len(ciphertext))
	status.SHA256 = manifest.SHA256
	return finish(nil)
}

func (s *Service) currentManifest(ctx context.Context, key string) (Manifest, bool) {
	reader, err := s.opts.Objects.Get(ctx, key)
	if err != nil {
		return Manifest{}, false
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, 1<<20))
	if err != nil {
		return Manifest{}, false
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, false
	}
	if err := manifest.Validate(); err != nil {
		return Manifest{}, false
	}
	return manifest, true
}
