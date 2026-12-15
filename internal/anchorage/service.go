package anchorage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/keyescrow"
)

// State is the anchorage custody state.
type State string

const (
	// Moored means no keyset is in memory and value routes must be refused.
	Moored State = "moored"
	// Underway means the keyset is loaded and served.
	Underway State = "underway"
)

var (
	// ErrNotInitialized means no keyset envelope exists.
	ErrNotInitialized = errors.New("anchorage is not initialized")
	// ErrAlreadyInitialized means an envelope already exists.
	ErrAlreadyInitialized = errors.New("anchorage is already initialized")
	// ErrMoored means the keyset is not loaded.
	ErrMoored = errors.New("anchorage is moored")
	// ErrInvalidKeyset means the supplied bytes are not an AEAD Tink keyset.
	ErrInvalidKeyset = errors.New("invalid keyset")
	// ErrBackupNotConfigured means no envelope backup sink is configured.
	ErrBackupNotConfigured = errors.New("anchorage backup is not configured")
)

// BackupStatus is the last envelope upload result.
type BackupStatus struct {
	LastAt    time.Time `json:"last_at,omitempty"`
	LastError string    `json:"last_error,omitempty"`
}

// BackupSink persists the encrypted envelope outside the cluster.
type BackupSink interface {
	Save(ctx context.Context, envelope []byte) error
}

// Status is the secret-free service view.
type Status struct {
	State        State         `json:"state"`
	Initialized  bool          `json:"initialized"`
	Version      uint64        `json:"version"`
	PrimaryKeyID uint32        `json:"primary_key_id,omitempty"`
	KeyIDs       []uint32      `json:"key_ids,omitempty"`
	Peers        []string      `json:"peers,omitempty"`
	UpdatedAt    time.Time     `json:"updated_at"`
	Backup       *BackupStatus `json:"backup,omitempty"`
}

// Options configures a Service.
type Options struct {
	Store  Store
	Token  string
	Peers  []string
	Logger *slog.Logger
	KDF    KDFParams
	Client *http.Client
	Now    func() time.Time
	Backup BackupSink
}

// Service owns the keyset state machine. The keyset and KEK live only in
// memory and only while underway.
type Service struct {
	store  Store
	token  string
	peers  []string
	logger *slog.Logger
	kdf    KDFParams
	client *http.Client
	now    func() time.Time
	backup BackupSink

	backupAt  time.Time
	backupErr string

	mu        sync.RWMutex
	state     State
	keyset    []byte
	kek       []byte
	params    KDFParams
	salt      []byte
	version   uint64
	primaryID uint32
	keyIDs    []uint32
	updated   time.Time
}

// New reads envelope metadata without decrypting it and starts moored.
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("anchorage: store is required")
	}
	s := &Service{
		store:  opts.Store,
		token:  opts.Token,
		peers:  append([]string(nil), opts.Peers...),
		logger: opts.Logger,
		kdf:    opts.KDF,
		client: opts.Client,
		now:    opts.Now,
		backup: opts.Backup,
		state:  Moored,
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	if s.kdf.Algorithm == "" {
		s.kdf = DefaultKDF()
	}
	if s.client == nil {
		s.client = &http.Client{Timeout: 3 * time.Second}
	}
	if s.now == nil {
		s.now = time.Now
	}
	raw, err := s.store.Load()
	switch {
	case errors.Is(err, ErrStoreEmpty):
		s.updated = s.now().UTC()
	case err != nil:
		return nil, err
	default:
		version, updated, err := inspectEnvelope(raw)
		if err != nil {
			return nil, err
		}
		s.version = version
		s.updated = updated
	}
	return s, nil
}

// Init creates the first keyset and stores it encrypted. The service stays
// moored until CastOff.
func (s *Service) Init(ctx context.Context, passphrase string) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	exists, err := s.store.Exists()
	if err != nil {
		return Status{}, err
	}
	if exists {
		return Status{}, ErrAlreadyInitialized
	}
	keyset, err := crypto.GenerateKeyset()
	if err != nil {
		return Status{}, err
	}
	raw, kek, _, err := sealNew(keyset, passphrase, s.kdf, 1, s.now().UTC())
	if err != nil {
		return Status{}, err
	}
	if err := s.store.Save(raw); err != nil {
		return Status{}, err
	}
	_ = s.recordBackup(ctx, raw)
	wipe(keyset)
	wipe(kek)
	s.mu.Lock()
	s.version = 1
	s.updated = s.now().UTC()
	s.mu.Unlock()
	s.logger.Info("anchorage initialized")
	return s.Status(), nil
}

// CastOff decrypts the stored keyset and serves it.
func (s *Service) CastOff(ctx context.Context, passphrase string) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	raw, err := s.store.Load()
	if errors.Is(err, ErrStoreEmpty) {
		return Status{}, ErrNotInitialized
	}
	if err != nil {
		return Status{}, err
	}
	sealed, err := openEnvelope(raw, passphrase)
	if err != nil {
		return Status{}, err
	}
	primary, ids, err := crypto.InspectKeyset(sealed.Keyset)
	if err != nil {
		wipe(sealed.Keyset)
		wipe(sealed.KEK)
		return Status{}, ErrInvalidKeyset
	}
	now := s.now().UTC()
	s.mu.Lock()
	wipe(s.keyset)
	wipe(s.kek)
	s.keyset = sealed.Keyset
	s.kek = sealed.KEK
	s.params = sealed.Params
	s.salt = append([]byte(nil), sealed.Salt...)
	s.version = sealed.Version
	s.primaryID = primary
	s.keyIDs = ids
	s.state = Underway
	s.updated = now
	s.mu.Unlock()
	s.logger.Info("anchorage underway", "version", sealed.Version)
	return s.Status(), nil
}

// CastOffInit creates the keyset when the store is empty and then casts off.
// It is the one-step bootstrap used by a fresh installation.
func (s *Service) CastOffInit(ctx context.Context, passphrase string) (Status, error) {
	exists, err := s.store.Exists()
	if err != nil {
		return Status{}, err
	}
	if !exists {
		if _, err := s.Init(ctx, passphrase); err != nil {
			return Status{}, err
		}
	}
	return s.CastOff(ctx, passphrase)
}

// Moor drops key material from memory.
func (s *Service) Moor() Status {
	s.mu.Lock()
	wipe(s.keyset)
	wipe(s.kek)
	s.keyset = nil
	s.kek = nil
	s.params = KDFParams{}
	s.salt = nil
	s.primaryID = 0
	s.keyIDs = nil
	s.state = Moored
	s.updated = s.now().UTC()
	s.mu.Unlock()
	s.logger.Info("anchorage moored")
	return s.Status()
}

// Status reports the current state without key material.
func (s *Service) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := Status{
		State:        s.state,
		Initialized:  s.version > 0,
		Version:      s.version,
		PrimaryKeyID: s.primaryID,
		Peers:        append([]string(nil), s.peers...),
		UpdatedAt:    s.updated,
	}
	if len(s.keyIDs) > 0 {
		out.KeyIDs = append([]uint32(nil), s.keyIDs...)
	}
	if s.backup != nil {
		out.Backup = &BackupStatus{LastAt: s.backupAt, LastError: s.backupErr}
	}
	return out
}

// recordBackup uploads the encrypted envelope and records the result. A failed
// backup never rolls back a successful local save.
func (s *Service) recordBackup(ctx context.Context, envelope []byte) error {
	if s.backup == nil {
		return nil
	}
	err := s.backup.Save(ctx, envelope)
	s.mu.Lock()
	if err == nil {
		s.backupAt = s.now().UTC()
		s.backupErr = ""
	} else {
		s.backupErr = err.Error()
	}
	s.mu.Unlock()
	if err != nil {
		s.logger.Warn("anchorage envelope backup failed", "error", err)
	}
	return err
}

// BackupNow uploads the current encrypted envelope.
func (s *Service) BackupNow(ctx context.Context) (BackupStatus, error) {
	if s.backup == nil {
		return BackupStatus{}, ErrBackupNotConfigured
	}
	raw, err := s.store.Load()
	if errors.Is(err, ErrStoreEmpty) {
		return BackupStatus{}, ErrNotInitialized
	}
	if err != nil {
		return BackupStatus{}, err
	}
	if err := s.recordBackup(ctx, raw); err != nil {
		return BackupStatus{LastError: err.Error()}, err
	}
	s.mu.RLock()
	status := BackupStatus{LastAt: s.backupAt, LastError: s.backupErr}
	s.mu.RUnlock()
	return status, nil
}

// ListBackups returns metadata for envelope backup objects. It never reads the
// encrypted objects.
func (s *Service) ListBackups(ctx context.Context) ([]BackupObject, error) {
	if s.backup == nil {
		return nil, ErrBackupNotConfigured
	}
	lister, ok := s.backup.(BackupLister)
	if !ok {
		return nil, ErrBackupNotConfigured
	}
	return lister.List(ctx)
}

// Underway reports whether the keyset is loaded.
func (s *Service) Underway() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state == Underway
}

// Export returns copies of the keyset, KEK and envelope parameters for a
// trusted peer.
func (s *Service) Export() (keyset, kek []byte, params KDFParams, salt []byte, version uint64, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state != Underway {
		return nil, nil, KDFParams{}, nil, 0, ErrMoored
	}
	return append([]byte(nil), s.keyset...), append([]byte(nil), s.kek...), s.params, append([]byte(nil), s.salt...), s.version, nil
}

// Keyset returns a copy of the loaded keyset.
func (s *Service) Keyset() ([]byte, uint64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state != Underway {
		return nil, 0, ErrMoored
	}
	return append([]byte(nil), s.keyset...), s.version, nil
}

// ReplaceKeyset re-encrypts a rotated keyset with the loaded KEK and bumps the
// version.
func (s *Service) ReplaceKeyset(ctx context.Context, keyset []byte) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	if _, _, err := crypto.InspectKeyset(keyset); err != nil {
		return Status{}, ErrInvalidKeyset
	}
	s.mu.RLock()
	if s.state != Underway {
		s.mu.RUnlock()
		return Status{}, ErrMoored
	}
	kek := append([]byte(nil), s.kek...)
	params := s.params
	salt := append([]byte(nil), s.salt...)
	version := s.version
	s.mu.RUnlock()
	defer wipe(kek)

	next := version + 1
	raw, err := sealWithKEK(keyset, kek, params, salt, next, s.now().UTC())
	if err != nil {
		return Status{}, err
	}
	if err := s.store.Save(raw); err != nil {
		return Status{}, err
	}
	_ = s.recordBackup(ctx, raw)
	primary, ids, err := crypto.InspectKeyset(keyset)
	if err != nil {
		return Status{}, ErrInvalidKeyset
	}
	s.mu.Lock()
	wipe(s.keyset)
	s.keyset = append([]byte(nil), keyset...)
	s.version = next
	s.primaryID = primary
	s.keyIDs = ids
	s.updated = s.now().UTC()
	s.mu.Unlock()
	s.logger.Info("anchorage keyset replaced", "version", next, "primary_key_id", primary)
	return s.Status(), nil
}

// Reload picks up a newer envelope written by a peer. It reports whether the
// in-memory keyset changed.
func (s *Service) Reload(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.RLock()
	if s.state != Underway || len(s.kek) == 0 {
		s.mu.RUnlock()
		return false, nil
	}
	kek := append([]byte(nil), s.kek...)
	current := s.version
	s.mu.RUnlock()
	defer wipe(kek)

	raw, err := s.store.Load()
	if errors.Is(err, ErrStoreEmpty) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	sealed, err := openEnvelopeWithKEK(raw, kek)
	if err != nil {
		return false, err
	}
	if sealed.Version <= current {
		wipe(sealed.Keyset)
		return false, nil
	}
	primary, ids, err := crypto.InspectKeyset(sealed.Keyset)
	if err != nil {
		wipe(sealed.Keyset)
		return false, ErrInvalidKeyset
	}
	s.mu.Lock()
	wipe(s.keyset)
	s.keyset = sealed.Keyset
	s.params = sealed.Params
	s.salt = append([]byte(nil), sealed.Salt...)
	s.version = sealed.Version
	s.primaryID = primary
	s.keyIDs = ids
	s.updated = s.now().UTC()
	s.mu.Unlock()
	s.logger.Info("anchorage keyset reloaded", "version", sealed.Version, "primary_key_id", primary)
	return true, nil
}

// Import seals a recovered keyset under a new passphrase and goes underway.
func (s *Service) Import(ctx context.Context, passphrase string, keyset []byte) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	primary, ids, err := crypto.InspectKeyset(keyset)
	if err != nil {
		return Status{}, ErrInvalidKeyset
	}
	s.mu.RLock()
	version := s.version
	s.mu.RUnlock()
	if version == 0 {
		version = 1
	} else {
		version++
	}
	raw, kek, salt, err := sealNew(keyset, passphrase, s.kdf, version, s.now().UTC())
	if err != nil {
		return Status{}, err
	}
	if err := s.store.Save(raw); err != nil {
		wipe(kek)
		return Status{}, err
	}
	_ = s.recordBackup(ctx, raw)
	s.mu.Lock()
	wipe(s.keyset)
	wipe(s.kek)
	s.keyset = append([]byte(nil), keyset...)
	s.kek = kek
	s.params = s.kdf
	s.salt = salt
	s.version = version
	s.primaryID = primary
	s.keyIDs = ids
	s.state = Underway
	s.updated = s.now().UTC()
	s.mu.Unlock()
	s.logger.Info("anchorage keyset imported", "version", version, "primary_key_id", primary)
	return s.Status(), nil
}

// Lifeboat returns the loaded keyset age-encrypted to recipient.
func (s *Service) Lifeboat(recipient string) ([]byte, error) {
	keyset, _, err := s.Keyset()
	if err != nil {
		return nil, err
	}
	defer wipe(keyset)
	ciphertext, _, err := keyescrow.WrapBytes(keyset, recipient)
	if err != nil {
		return nil, err
	}
	return ciphertext, nil
}

// Tow asks configured peers for the keyset and KEK. It reports whether this
// call took the service underway.
func (s *Service) Tow(ctx context.Context) (bool, error) {
	if s.Underway() {
		return false, nil
	}
	var lastErr error
	for _, peer := range s.peers {
		peer = strings.TrimSuffix(strings.TrimSpace(peer), "/")
		if peer == "" {
			continue
		}
		version, keyset, kek, params, salt, err := s.towPeer(ctx, peer)
		if err != nil {
			lastErr = err
			continue
		}
		primary, ids, err := crypto.InspectKeyset(keyset)
		if err != nil || len(kek) != kdfKeyLength || params.validate() != nil || len(salt) != saltLength {
			wipe(keyset)
			wipe(kek)
			lastErr = fmt.Errorf("peer %s returned an invalid keyset", peer)
			continue
		}
		s.mu.Lock()
		if s.state == Underway {
			s.mu.Unlock()
			return false, nil
		}
		wipe(s.keyset)
		wipe(s.kek)
		s.keyset = keyset
		s.kek = kek
		s.params = params
		s.salt = salt
		s.version = version
		s.primaryID = primary
		s.keyIDs = ids
		s.state = Underway
		s.updated = s.now().UTC()
		s.mu.Unlock()
		s.logger.Info("anchorage took a tow", "peer", peer, "version", version)
		return true, nil
	}
	return false, lastErr
}

type towResponse struct {
	Version uint64    `json:"version"`
	Keyset  []byte    `json:"keyset"`
	KEK     []byte    `json:"kek"`
	Params  KDFParams `json:"params"`
	Salt    []byte    `json:"salt"`
}

func (s *Service) towPeer(ctx context.Context, peer string) (uint64, []byte, []byte, KDFParams, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peer+"/v1/anchorage/tow", nil)
	if err != nil {
		return 0, nil, nil, KDFParams{}, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, nil, nil, KDFParams{}, nil, fmt.Errorf("peer %s: %w", peer, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, nil, nil, KDFParams{}, nil, fmt.Errorf("peer %s returned HTTP %d", peer, resp.StatusCode)
	}
	var body towResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, nil, nil, KDFParams{}, nil, fmt.Errorf("peer %s returned an invalid tow", peer)
	}
	if body.Version == 0 || len(body.Keyset) == 0 || len(body.KEK) == 0 || len(body.Salt) == 0 {
		return 0, nil, nil, KDFParams{}, nil, fmt.Errorf("peer %s returned an incomplete tow", peer)
	}
	return body.Version, body.Keyset, body.KEK, body.Params, body.Salt, nil
}
