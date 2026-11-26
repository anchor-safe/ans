// Command ans-backend serves the Anchor Safe API.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/config"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/bbolt"
	raftstore "github.com/anchor-safe/ans/internal/store/raft"
	"github.com/anchor-safe/ans/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ans-backend:", err)
		os.Exit(1)
	}
}

func run() error {
	flags := config.NewFlagSet()
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	cfg, err := config.Load(flags)
	if err != nil {
		return err
	}
	if cfg.RaftID == "" {
		if hostname, err := os.Hostname(); err == nil {
			cfg.RaftID = hostname
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	if cfg.InitKey {
		if _, err := crypto.LoadOrCreate(cfg.KeyFile); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "key is ready at", cfg.KeyFile)
		return nil
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))
	logger.Info("starting anchor safe", "config", cfg.Redacted())

	var keyRing *crypto.KeyRing
	if loaded, keyErr := crypto.LoadOrCreate(cfg.KeyFile); keyErr != nil {
		logger.Error("encryption key is unavailable; value endpoints will fail", "error", keyErr)
	} else {
		keyRing = loaded
	}

	var (
		backendStore  store.Store
		identityStore authz.Store
		leader        api.LeaderResolver
		cluster       api.ClusterInfo
	)

	if cfg.RaftEnabled {
		node, err := startRaft(cfg, logger)
		if err != nil {
			return err
		}
		replicated := raftstore.NewStore(node)
		backendStore = replicated
		identityStore = replicated
		leader = leaderAdapter{node: node, apiPort: listenPort(cfg.Listen)}
		cluster = clusterAdapter{node: node}
	} else {
		local, err := bbolt.Open(cfg.DataDir)
		if err != nil {
			return err
		}
		backendStore = local
		identityStore = local
	}
	defer backendStore.Close()

	uiHandler, uiErr := ui.New()
	if uiErr != nil {
		logger.Error("ui assets are unavailable; serving the API only", "error", uiErr)
	}

	server, err := api.New(api.Options{
		Store:      backendStore,
		Keys:       keyRing,
		Identities: identityStore,
		Audit:      audit.New(os.Stdout),
		Token:      cfg.Token,
		Logger:     logger,
		Leader:     leader,
		Cluster:    cluster,
		UI:         uiHandler,
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- httpServer.ListenAndServe() }()
	logger.Info("listening", "addr", cfg.Listen)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func startRaft(cfg config.Config, logger *slog.Logger) (*raftstore.Node, error) {
	tlsConfig, err := peerTLS(cfg)
	if err != nil {
		return nil, err
	}
	peers, err := parsePeers(cfg.RaftPeers)
	if err != nil {
		return nil, err
	}
	node, err := raftstore.New(raftstore.Options{
		ID:               cfg.RaftID,
		DataDir:          cfg.DataDir,
		BindAddress:      cfg.RaftBind,
		AdvertiseAddress: cfg.RaftAdvertise,
		TLSConfig:        tlsConfig,
		Timeouts:         raftstore.DefaultTimeouts(),
	})
	if err != nil {
		return nil, err
	}

	probe := peerProbe(splitList(cfg.RaftProbeURLs), cfg.Token)
	deadline := time.Now().Add(60 * time.Second)
	for {
		bootstrapped, err := node.BootstrapIfNeeded(context.Background(), raftstore.BootstrapOptions{
			Enabled:   cfg.RaftBootstrap,
			Single:    cfg.RaftSingle,
			Peers:     peers,
			PeerProbe: probe,
		})
		if err == nil {
			if bootstrapped {
				logger.Info("cluster bootstrapped")
			}
			break
		}
		if time.Now().After(deadline) {
			logger.Error("bootstrap did not complete; waiting for a leader", "error", err)
			break
		}
		logger.Warn("bootstrap deferred", "error", err)
		time.Sleep(time.Second)
	}

	ensureMeta(node, logger)
	return node, nil
}

func ensureMeta(node *raftstore.Node, logger *slog.Logger) {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := node.FSM().Meta(); err == nil {
			return
		}
		if node.IsLeader() {
			if err := node.InitMeta(newID(), newID()); err != nil {
				logger.Warn("could not initialize the store identity", "error", err)
			} else {
				logger.Info("store identity initialized")
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	logger.Error("store identity was not initialized; the node will stay not ready")
}

func peerProbe(urls []string, token string) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		if len(urls) == 0 {
			return false, nil
		}
		client := &http.Client{Timeout: 2 * time.Second}
		reachable := 0
		for _, base := range urls {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+"/v1/cluster", nil)
			if err != nil {
				continue
			}
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			var body struct {
				ClusterID string `json:"cluster_id"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				reachable++
			}
			if body.ClusterID != "" {
				return true, nil
			}
		}
		if reachable == 0 {
			return false, errors.New("no peer could be reached to check for an existing cluster")
		}
		return false, nil
	}
}

func parsePeers(raw string) ([]hraft.Server, error) {
	var peers []hraft.Server
	for _, part := range splitList(raw) {
		id, address, ok := strings.Cut(part, "@")
		if !ok || id == "" || address == "" {
			return nil, fmt.Errorf("invalid peer %q, want id@address", part)
		}
		peers = append(peers, hraft.Server{
			ID:       hraft.ServerID(id),
			Address:  hraft.ServerAddress(address),
			Suffrage: hraft.Voter,
		})
	}
	return peers, nil
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func peerTLS(cfg config.Config) (*tls.Config, error) {
	if cfg.RaftTLSCert == "" {
		return nil, nil
	}
	certificate, err := tls.LoadX509KeyPair(cfg.RaftTLSCert, cfg.RaftTLSKey)
	if err != nil {
		return nil, fmt.Errorf("load peer certificate: %w", err)
	}
	caPEM, err := os.ReadFile(cfg.RaftTLSCA)
	if err != nil {
		return nil, fmt.Errorf("read peer CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("peer CA bundle is invalid")
	}
	return &tls.Config{
		Certificates: []tls.Certificate{certificate},
		RootCAs:      pool,
		ClientCAs:    pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS12,
	}, nil
}

func listenPort(listen string) string {
	_, port, err := net.SplitHostPort(listen)
	if err == nil && port != "" {
		return port
	}
	return "8080"
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

type leaderAdapter struct {
	node    *raftstore.Node
	apiPort string
}

func (l leaderAdapter) Leader(context.Context) (api.LeaderInfo, error) {
	if l.node.IsLeader() {
		return api.LeaderInfo{IsLeader: true}, nil
	}
	address, id := l.node.Leader()
	if id == "" {
		return api.LeaderInfo{}, nil
	}
	host, _, err := net.SplitHostPort(string(address))
	if err != nil {
		host = string(address)
	}
	return api.LeaderInfo{URL: "http://" + net.JoinHostPort(host, l.apiPort)}, nil
}

type clusterAdapter struct {
	node *raftstore.Node
}

func (c clusterAdapter) Status(context.Context) (api.ClusterStatus, error) {
	status := c.node.Status()
	out := api.ClusterStatus{
		ClusterID:    status.ClusterID,
		StoreID:      status.StoreID,
		Term:         status.Term,
		AppliedIndex: status.AppliedIndex,
	}
	if status.Leader != "" {
		leader := status.Leader
		out.Leader = &leader
	}
	for _, member := range status.Members {
		out.Members = append(out.Members, api.ClusterMember{
			ID:      member.ID,
			Address: member.Address,
			Voter:   member.Voter,
			Leader:  member.Leader,
		})
	}
	return out, nil
}

func logLevel(name string) slog.Level {
	switch name {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
