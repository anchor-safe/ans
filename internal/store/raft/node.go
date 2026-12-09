package raft

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	hraft "github.com/hashicorp/raft"
	raftboltdb "github.com/hashicorp/raft-boltdb/v2"
	bolt "go.etcd.io/bbolt"
)

// Timeouts controls Raft timing. Zero fields fall back to defaults.
type Timeouts struct {
	Heartbeat         time.Duration
	Election          time.Duration
	LeaderLease       time.Duration
	Commit            time.Duration
	Apply             time.Duration
	SnapshotInterval  time.Duration
	SnapshotThreshold uint64
	TrailingLogs      uint64
}

// DefaultTimeouts returns production-oriented timings.
func DefaultTimeouts() Timeouts {
	return Timeouts{
		Heartbeat:         500 * time.Millisecond,
		Election:          500 * time.Millisecond,
		LeaderLease:       250 * time.Millisecond,
		Commit:            50 * time.Millisecond,
		Apply:             10 * time.Second,
		SnapshotInterval:  30 * time.Second,
		SnapshotThreshold: 8192,
		TrailingLogs:      1024,
	}
}

func (t Timeouts) withDefaults() Timeouts {
	d := DefaultTimeouts()
	if t.Heartbeat == 0 {
		t.Heartbeat = d.Heartbeat
	}
	if t.Election == 0 {
		t.Election = d.Election
	}
	if t.LeaderLease == 0 {
		t.LeaderLease = d.LeaderLease
	}
	if t.Commit == 0 {
		t.Commit = d.Commit
	}
	if t.Apply == 0 {
		t.Apply = d.Apply
	}
	if t.SnapshotInterval == 0 {
		t.SnapshotInterval = d.SnapshotInterval
	}
	if t.SnapshotThreshold == 0 {
		t.SnapshotThreshold = d.SnapshotThreshold
	}
	if t.TrailingLogs == 0 {
		t.TrailingLogs = d.TrailingLogs
	}
	return t
}

// Options configures a Node. Tests inject Transport and the in-memory stores;
// production leaves them nil to use the data directory and TLS listener.
type Options struct {
	ID               string
	DataDir          string
	BindAddress      string
	AdvertiseAddress string
	TLSConfig        *tls.Config
	Transport        hraft.Transport
	LogStore         hraft.LogStore
	StableStore      hraft.StableStore
	SnapshotStore    hraft.SnapshotStore
	FSM              *FSM
	Timeouts         Timeouts
	Logger           *slog.Logger
}

type owned struct {
	fsmDB     *bolt.DB
	boltStore *raftboltdb.BoltStore
	transport bool
}

// Node owns a Raft instance, its FSM and the transport.
type Node struct {
	id            string
	raft          *hraft.Raft
	transport     hraft.Transport
	logStore      hraft.LogStore
	stableStore   hraft.StableStore
	snapshotStore hraft.SnapshotStore
	fsm           *FSM
	owned         owned
	applyTimeout  time.Duration
	shutdownOnce  sync.Once
	verifyCalls   atomic.Uint64
	barrierMu     sync.Mutex
	barrierTerm   uint64
}

// New opens the stores and starts a Raft node.
func New(opts Options) (*Node, error) {
	if opts.ID == "" {
		return nil, errors.New("raft: node id is required")
	}
	timeouts := opts.Timeouts.withDefaults()
	n := &Node{id: opts.ID, applyTimeout: timeouts.Apply}

	if opts.FSM != nil {
		n.fsm = opts.FSM
	} else {
		if opts.DataDir == "" {
			return nil, errors.New("raft: data dir or fsm is required")
		}
		if err := os.MkdirAll(opts.DataDir, 0o700); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
		db, err := bolt.Open(filepath.Join(opts.DataDir, "store.db"), 0o600, &bolt.Options{Timeout: 2 * time.Second})
		if err != nil {
			return nil, fmt.Errorf("open fsm database: %w", err)
		}
		n.owned.fsmDB = db
		n.fsm, err = NewFSM(db)
		if err != nil {
			n.closeOwned()
			return nil, err
		}
	}

	if opts.LogStore != nil && opts.StableStore != nil {
		n.logStore, n.stableStore = opts.LogStore, opts.StableStore
	} else {
		logStore, err := raftboltdb.NewBoltStore(filepath.Join(opts.DataDir, "raft.db"))
		if err != nil {
			n.closeOwned()
			return nil, fmt.Errorf("open raft log: %w", err)
		}
		n.logStore, n.stableStore = logStore, logStore
		n.owned.boltStore = logStore
	}

	if opts.SnapshotStore != nil {
		n.snapshotStore = opts.SnapshotStore
	} else {
		snapshotStore, err := hraft.NewFileSnapshotStore(opts.DataDir, 2, io.Discard)
		if err != nil {
			n.closeOwned()
			return nil, fmt.Errorf("open snapshot store: %w", err)
		}
		n.snapshotStore = snapshotStore
	}

	if opts.Transport != nil {
		n.transport = opts.Transport
	} else {
		if opts.BindAddress == "" || opts.AdvertiseAddress == "" {
			n.closeOwned()
			return nil, errors.New("raft: bind and advertise addresses are required")
		}
		layer, err := newStreamLayer(opts.BindAddress, opts.AdvertiseAddress, opts.TLSConfig)
		if err != nil {
			n.closeOwned()
			return nil, err
		}
		n.transport = hraft.NewNetworkTransport(layer, 3, 10*time.Second, io.Discard)
		n.owned.transport = true
	}

	config := hraft.DefaultConfig()
	config.LocalID = hraft.ServerID(opts.ID)
	config.HeartbeatTimeout = timeouts.Heartbeat
	config.ElectionTimeout = timeouts.Election
	config.LeaderLeaseTimeout = timeouts.LeaderLease
	config.CommitTimeout = timeouts.Commit
	config.SnapshotInterval = timeouts.SnapshotInterval
	config.SnapshotThreshold = timeouts.SnapshotThreshold
	config.TrailingLogs = timeouts.TrailingLogs
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	config.LogOutput = raftLogWriter{logger: logger}

	r, err := hraft.NewRaft(config, n.fsm, n.logStore, n.stableStore, n.snapshotStore, n.transport)
	if err != nil {
		n.closeOwned()
		return nil, fmt.Errorf("start raft: %w", err)
	}
	n.raft = r
	return n, nil
}

// ID returns the local server ID.
func (n *Node) ID() string { return n.id }

// FSM returns the local state machine.
func (n *Node) FSM() *FSM { return n.fsm }

// IsLeader reports whether this node is the current leader.
func (n *Node) IsLeader() bool { return n.raft.State() == hraft.Leader }

// Leader returns the current leader address and ID, or empty values.
func (n *Node) Leader() (hraft.ServerAddress, hraft.ServerID) { return n.raft.LeaderWithID() }

// State returns the Raft role.
func (n *Node) State() hraft.RaftState { return n.raft.State() }

// VerifyLeader confirms leadership with quorum.
func (n *Node) VerifyLeader() error {
	n.verifyCalls.Add(1)
	return n.raft.VerifyLeader().Error()
}

// VerifyCalls reports how many leadership checks this process performed.
func (n *Node) VerifyCalls() uint64 { return n.verifyCalls.Load() }

// Bootstrap initializes the cluster configuration. It must be called at most once.
func (n *Node) Bootstrap(servers []hraft.Server) error {
	return n.raft.BootstrapCluster(hraft.Configuration{Servers: servers}).Error()
}

// AppliedIndex returns the last applied log index.
func (n *Node) AppliedIndex() uint64 { return n.raft.AppliedIndex() }

// WaitLeaderApplied ensures the leader has applied its current-term log before
// serving a read. A single barrier is used per term, so a newly elected or
// restarted leader cannot serve an intermediate replay state.
func (n *Node) WaitLeaderApplied(ctx context.Context, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = n.applyTimeout
	}
	term := n.raft.CurrentTerm()
	n.barrierMu.Lock()
	defer n.barrierMu.Unlock()
	if term != 0 && n.barrierTerm == term {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if err := n.raft.Barrier(timeout).Error(); err != nil {
		return fmt.Errorf("raft: barrier: %w", err)
	}
	if term != 0 {
		n.barrierTerm = term
	}
	return nil
}

// Stats exposes Raft counters for diagnostics.
func (n *Node) Stats() map[string]string { return n.raft.Stats() }

// ApplyCommand proposes a command and waits for the FSM result.
func (n *Node) ApplyCommand(cmd command) (ApplyResult, error) {
	raw, err := json.Marshal(cmd)
	if err != nil {
		return ApplyResult{}, fmt.Errorf("encode command: %w", err)
	}
	future := n.raft.Apply(raw, n.applyTimeout)
	if err := future.Error(); err != nil {
		return ApplyResult{}, err
	}
	result, _ := future.Response().(ApplyResult)
	return result, nil
}

// Shutdown stops Raft and closes owned resources. It is idempotent.
func (n *Node) Shutdown() error {
	n.shutdownOnce.Do(func() {
		if n.raft != nil {
			_ = n.raft.Shutdown().Error()
		}
		n.closeOwned()
	})
	return nil
}

func (n *Node) closeOwned() {
	if n.owned.transport && n.transport != nil {
		if closer, ok := n.transport.(io.Closer); ok {
			_ = closer.Close()
		}
	}
	if n.owned.boltStore != nil {
		_ = n.owned.boltStore.Close()
	}
	if n.owned.fsmDB != nil {
		_ = n.owned.fsmDB.Close()
	}
}

type raftLogWriter struct {
	logger *slog.Logger
}

// Write forwards one Raft log line without interpolating command payloads.
func (w raftLogWriter) Write(p []byte) (int, error) {
	line := strings.TrimSpace(string(p))
	if line == "" {
		return len(p), nil
	}
	level := slog.LevelDebug
	lower := strings.ToLower(line)
	if strings.Contains(lower, "error") || strings.Contains(lower, "fail") || strings.Contains(lower, "warn") {
		level = slog.LevelWarn
	}
	w.logger.Log(context.Background(), level, "raft", "message", line)
	return len(p), nil
}

// stringAddr keeps a Raft advertise address as its configured DNS name.
// Raft publishes Addr() as the leader address and the API forwards HTTP
// requests to it, so resolving once at startup can pin a previous pod IP.
type stringAddr string

func (a stringAddr) Network() string { return "tcp" }
func (a stringAddr) String() string  { return string(a) }

type streamLayer struct {
	listener      net.Listener
	advertiseName string
	tlsConfig     *tls.Config
}

func newStreamLayer(bind, advertise string, tlsConfig *tls.Config) (*streamLayer, error) {
	listener, err := net.Listen("tcp", bind)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", bind, err)
	}
	if tlsConfig != nil {
		listener = tls.NewListener(listener, tlsConfig)
	}
	if _, err := net.ResolveTCPAddr("tcp", advertise); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("resolve advertise address %s: %w", advertise, err)
	}
	return &streamLayer{listener: listener, advertiseName: advertise, tlsConfig: tlsConfig}, nil
}

func (s *streamLayer) Dial(address hraft.ServerAddress, timeout time.Duration) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: timeout}
	if s.tlsConfig != nil {
		return tls.DialWithDialer(dialer, "tcp", string(address), s.tlsConfig)
	}
	return dialer.Dial("tcp", string(address))
}

func (s *streamLayer) Accept() (net.Conn, error) { return s.listener.Accept() }
func (s *streamLayer) Close() error              { return s.listener.Close() }
func (s *streamLayer) Addr() net.Addr            { return stringAddr(s.advertiseName) }

// Member describes one Raft member.
type Member struct {
	ID      string
	Address string
	Voter   bool
	Leader  bool
}

// Status is a point-in-time, secret-free view of the cluster.
type Status struct {
	ClusterID    string
	StoreID      string
	Leader       string
	Term         uint64
	AppliedIndex uint64
	Members      []Member
}

// Status returns the current cluster view.
func (n *Node) Status() Status {
	meta, _ := n.fsm.Meta()
	_, leaderID := n.raft.LeaderWithID()
	term, _ := strconv.ParseUint(n.raft.Stats()["term"], 10, 64)
	status := Status{
		ClusterID:    meta.ClusterID,
		StoreID:      meta.StoreID,
		Leader:       string(leaderID),
		Term:         term,
		AppliedIndex: n.raft.AppliedIndex(),
	}
	if future := n.raft.GetConfiguration(); future.Error() == nil {
		for _, server := range future.Configuration().Servers {
			status.Members = append(status.Members, Member{
				ID:      string(server.ID),
				Address: string(server.Address),
				Voter:   server.Suffrage == hraft.Voter,
				Leader:  server.ID == leaderID,
			})
		}
	}
	sort.Slice(status.Members, func(i, j int) bool { return status.Members[i].ID < status.Members[j].ID })
	return status
}

// InitMeta applies the one-time replicated identity command.
func (n *Node) InitMeta(storeID, clusterID string) error {
	result, err := n.ApplyCommand(command{Op: opInitMeta, StoreID: storeID, ClusterID: clusterID})
	if err != nil {
		return err
	}
	if result.Code != "" {
		return fmt.Errorf("init meta: %s", result.Message)
	}
	return nil
}
