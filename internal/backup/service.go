package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	// ErrBusy is returned when a backup is already running.
	ErrBusy = errors.New("backup already running")
	// ErrDisabled is returned when backups are not configured.
	ErrDisabled = errors.New("backup is disabled")
)

// SnapshotSource produces a consistent document and its applied index (0 for
// a single-node bbolt store).
type SnapshotSource interface {
	Snapshot(ctx context.Context) (Document, uint64, error)
}

// StreamingSnapshotSource writes the schema-4 document directly to w and
// returns its meta plus the applied index. When implemented, the backup service
// avoids materializing the whole document.
type StreamingSnapshotSource interface {
	Stream(ctx context.Context, w io.Writer) (Meta, uint64, error)
}

// SnapshotSourceFunc adapts a function to SnapshotSource.
type SnapshotSourceFunc func(context.Context) (Document, uint64, error)

func (f SnapshotSourceFunc) Snapshot(ctx context.Context) (Document, uint64, error) {
	return f(ctx)
}

// RunStatus is the outcome of one backup attempt.
type RunStatus struct {
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
	OK             bool      `json:"ok"`
	Error          string    `json:"error,omitempty"`
	ObjectKey      string    `json:"object_key,omitempty"`
	ManifestKey    string    `json:"manifest_key,omitempty"`
	Size           int64     `json:"size,omitempty"`
	SHA256         string    `json:"sha256,omitempty"`
	Pruned         int       `json:"pruned,omitempty"`
	RetentionError string    `json:"retention_error,omitempty"`
}

// RetentionStatus is the value-free retention policy exposed by the admin API.
type RetentionStatus struct {
	MaxSnapshots int    `json:"max_snapshots"`
	MaxAge       string `json:"max_age,omitempty"`
	MinSnapshots int    `json:"min_snapshots"`
	Enabled      bool   `json:"enabled"`
}

// Status is the current service state exposed by the admin API.
type Status struct {
	Enabled   bool            `json:"enabled"`
	Bucket    string          `json:"bucket,omitempty"`
	Prefix    string          `json:"prefix,omitempty"`
	Schedule  string          `json:"schedule,omitempty"`
	Running   bool            `json:"running"`
	Last      *RunStatus      `json:"last,omitempty"`
	NextRun   *time.Time      `json:"next_run,omitempty"`
	Retention RetentionStatus `json:"retention"`
}

// ServiceOptions configures the backup service.
type ServiceOptions struct {
	Enabled    bool
	Source     SnapshotSource
	Objects    ObjectStore
	Bucket     string
	Prefix     string
	KeyFile    string
	KeyIDs     []uint32
	AppVersion string
	SSE        string
	Schedule   string
	Timeout    time.Duration
	Retention  RetentionPolicy
	TempDir    string
	Now        func() time.Time
	NewRunID   func() string
	Logger     *slog.Logger
}

// Service coordinates snapshot, archive and upload runs.
type Service struct {
	opts ServiceOptions
	now  func() time.Time
	id   func() string

	mu        sync.Mutex
	running   bool
	runCancel context.CancelFunc
	last      *RunStatus
	next      *time.Time
	wg        sync.WaitGroup
}

// NewService returns a backup service. Disabled services expose status but
// refuse Run/List.
func NewService(opts ServiceOptions) *Service {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	id := opts.NewRunID
	if id == nil {
		id = randomID
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	opts.Logger = logger
	if opts.Retention.MinSnapshots < 1 {
		opts.Retention.MinSnapshots = 1
	}
	if opts.Retention.MaxSnapshots > 0 && opts.Retention.MinSnapshots > opts.Retention.MaxSnapshots {
		opts.Retention.MinSnapshots = opts.Retention.MaxSnapshots
	}
	return &Service{opts: opts, now: now, id: id}
}

// Status returns a copy safe for the API to serialize.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := Status{
		Enabled:  s.opts.Enabled,
		Bucket:   s.opts.Bucket,
		Prefix:   s.opts.Prefix,
		Schedule: s.opts.Schedule,
		Running:  s.running,
		Retention: RetentionStatus{
			MaxSnapshots: s.opts.Retention.MaxSnapshots,
			MaxAge:       retentionAge(s.opts.Retention.MaxAge),
			MinSnapshots: s.opts.Retention.MinSnapshots,
			Enabled:      s.opts.Retention.Enabled(),
		},
	}
	if s.last != nil {
		copy := *s.last
		status.Last = &copy
	}
	if s.next != nil {
		copy := *s.next
		status.NextRun = &copy
	}
	return status
}

// SetNextRun records the scheduler's next planned run.
func (s *Service) SetNextRun(next time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = &next
}

// List returns objects under the configured prefix.
func (s *Service) List(ctx context.Context) ([]Object, error) {
	if !s.opts.Enabled || s.opts.Objects == nil {
		return nil, ErrDisabled
	}
	return s.opts.Objects.List(ctx, s.opts.Prefix)
}

// Run takes one snapshot and uploads it with a manifest. It refuses concurrent
// runs and leaves the previous status intact when the service is busy.
func (s *Service) Run(ctx context.Context) (*RunStatus, error) {
	if err := s.reserve(); err != nil {
		return nil, err
	}
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()
	return s.run(ctx)
}

// Start reserves a run and executes it asynchronously. The API uses it to
// return 202 without holding the request open.
func (s *Service) Start(ctx context.Context) error {
	if err := s.reserve(); err != nil {
		return err
	}
	ctx, cancel := s.withTimeout(ctx)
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

// Cancel stops the current asynchronous run, if any. The HTTP-triggered path
// is detached from the request context, so leadership loss can use this.
func (s *Service) Cancel() {
	s.mu.Lock()
	cancel := s.runCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Wait blocks until in-flight runs finish or ctx expires.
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

// Close cancels the current run and waits for it within ctx.
func (s *Service) Close(ctx context.Context) error {
	s.Cancel()
	return s.Wait(ctx)
}

// Running reports whether a run is active.
func (s *Service) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Service) reserve() error {
	if !s.opts.Enabled || s.opts.Source == nil || s.opts.Objects == nil {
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

func (s *Service) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.opts.Timeout > 0 {
		return context.WithTimeout(ctx, s.opts.Timeout)
	}
	return context.WithCancel(ctx)
}

func (s *Service) streamArchive(ctx context.Context, source StreamingSnapshotSource) (*Archive, Meta, uint64, error) {
	var meta Meta
	var applied uint64
	archive, err := WriteStream(s.opts.TempDir, func(w io.Writer) error {
		m, idx, streamErr := source.Stream(ctx, w)
		if streamErr == nil {
			meta = m
			applied = idx
		}
		return streamErr
	})
	return archive, meta, applied, err
}

func (s *Service) run(ctx context.Context) (*RunStatus, error) {
	started := s.now().UTC()
	status := &RunStatus{StartedAt: started}
	finish := func(err error) (*RunStatus, error) {
		status.FinishedAt = s.now().UTC()
		status.OK = err == nil
		if err != nil {
			status.Error = err.Error()
			s.opts.Logger.Error("backup failed", "error", err)
		} else {
			s.opts.Logger.Info("backup complete", "object", status.ObjectKey, "size", status.Size)
		}
		s.mu.Lock()
		s.running = false
		s.last = status
		s.mu.Unlock()
		return status, err
	}

	var archive *Archive
	var meta Meta
	var appliedIndex uint64
	var err error
	if streamer, ok := s.opts.Source.(StreamingSnapshotSource); ok {
		archive, meta, appliedIndex, err = s.streamArchive(ctx, streamer)
	} else {
		doc, idx, snapErr := s.opts.Source.Snapshot(ctx)
		if snapErr != nil {
			return finish(fmt.Errorf("snapshot: %w", snapErr))
		}
		if err := doc.Validate(); err != nil {
			return finish(err)
		}
		meta = doc.Meta
		appliedIndex = idx
		archive, err = WriteDocument(s.opts.TempDir, doc)
	}
	if err != nil {
		return finish(err)
	}
	defer archive.Remove()

	keyFingerprint, err := KeyFingerprint(s.opts.KeyFile)
	if err != nil {
		return finish(err)
	}

	clusterID := meta.ClusterID
	if clusterID == "" {
		clusterID = meta.StoreID
	}
	base := strings.Join([]string{
		strings.Trim(s.opts.Prefix, "/"),
		clusterID,
		started.Format("2006"),
		started.Format("01"),
		started.Format("02"),
		started.Format("20060102T150405Z") + "-" + s.id(),
	}, "/")
	objectKey := base + ".snapshot.json.gz"
	manifestKey := base + ".manifest.json"
	manifest := Manifest{
		FormatVersion: FormatVersion,
		SchemaVersion: meta.SchemaVersion,
		AppVersion:    s.opts.AppVersion,
		CreatedAt:     started,
		ClusterID:     meta.ClusterID,
		StoreID:       meta.StoreID,
		ObjectKey:     objectKey,
		Size:          archive.Size,
		SHA256:        archive.SHA256,
		Compression:   Compression,
		SSE:           s.opts.SSE,
		KeySHA256:     keyFingerprint,
		KeyIDs:        append([]uint32(nil), s.opts.KeyIDs...),
		AppliedIndex:  appliedIndex,
	}
	if err := manifest.Validate(); err != nil {
		return finish(err)
	}

	file, err := os.Open(archive.Path)
	if err != nil {
		return finish(fmt.Errorf("open archive: %w", err))
	}
	uploadErr := s.opts.Objects.Put(ctx, objectKey, file, archive.Size, "application/gzip")
	_ = file.Close()
	if uploadErr != nil {
		return finish(uploadErr)
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		return finish(fmt.Errorf("encode manifest: %w", err))
	}
	if err := s.opts.Objects.Put(ctx, manifestKey, bytes.NewReader(manifestRaw), int64(len(manifestRaw)), "application/json"); err != nil {
		return finish(err)
	}

	status.ObjectKey = objectKey
	status.ManifestKey = manifestKey
	status.Size = archive.Size
	status.SHA256 = archive.SHA256
	if s.opts.Retention.Enabled() {
		pruned, pruneErr := PruneBackups(ctx, s.opts.Objects, s.opts.Prefix, clusterID, s.opts.Retention, s.now().UTC())
		status.Pruned = pruned
		if pruneErr != nil {
			status.RetentionError = pruneErr.Error()
			s.opts.Logger.Warn("backup retention failed", "error", pruneErr, "pruned", pruned)
		} else {
			s.opts.Logger.Info("backup retention complete", "pruned", pruned)
		}
	}
	return finish(nil)
}

func retentionAge(value time.Duration) string {
	if value <= 0 {
		return ""
	}
	return value.String()
}

func randomID() string {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw)
}
