package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/pflag"

	"github.com/anchor-safe/ans/internal/anchorage"
)

// runAnchorage serves the keyset custody service. It is a separate process
// mode of the same binary: no store, no Raft, no value API.
func runAnchorage(args []string) error {
	fs := pflag.NewFlagSet("ans-backend anchorage", pflag.ContinueOnError)
	listen := fs.String("listen", ":8090", "HTTP listen address")
	dataDir := fs.String("data-dir", "", "directory holding the encrypted keyset envelope")
	kubeSecret := fs.String("kube-secret", "", "Kubernetes Secret as namespace/name; replaces --data-dir")
	kubeAPI := fs.String("kube-api", "", "Kubernetes API base URL (default in-cluster)")
	kubeToken := fs.String("kube-token-file", "", "Kubernetes bearer token file (default service account token)")
	kubeCA := fs.String("kube-ca", "", "Kubernetes CA bundle file (default service account CA)")
	token := fs.String("token", "", "bearer token for the /v1 API")
	tokenFile := fs.String("token-file", "", "file containing the bearer token")
	passphraseFile := fs.String("passphrase-file", "", "passphrase file; '-' reads stdin")
	initStore := fs.Bool("init", false, "create the first keyset when the store is empty")
	peers := fs.String("peers", "", "comma-separated peer base URLs for tow")
	logLevelName := fs.String("log-level", "info", "debug, info, warn or error")
	tlsCert := fs.String("tls-cert", "", "TLS certificate for the listener")
	tlsKey := fs.String("tls-key", "", "TLS private key for the listener")
	tlsCA := fs.String("tls-ca", "", "CA bundle for client certificates and peer verification")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*dataDir) == "" && strings.TrimSpace(*kubeSecret) == "" {
		return errors.New("--data-dir or --kube-secret is required")
	}
	if strings.TrimSpace(*dataDir) != "" && strings.TrimSpace(*kubeSecret) != "" {
		return errors.New("--data-dir and --kube-secret are mutually exclusive")
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		return errors.New("--tls-cert and --tls-key must be set together")
	}
	tokenValue, err := resolveAnchorageToken(*token, *tokenFile)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(*logLevelName)}))

	client, err := anchorageHTTPClient(*tlsCert, *tlsKey, *tlsCA)
	if err != nil {
		return err
	}
	var store anchorage.Store
	if *kubeSecret != "" {
		namespace, name, err := splitKubeSecret(*kubeSecret)
		if err != nil {
			return err
		}
		kubeStore, err := anchorage.NewKubeStore(anchorage.KubeOptions{
			Namespace: namespace,
			Name:      name,
			BaseURL:   *kubeAPI,
			TokenFile: *kubeToken,
			CAFile:    *kubeCA,
		})
		if err != nil {
			return err
		}
		store = kubeStore
	} else {
		store = anchorage.NewFileStore(anchorageStorePath(*dataDir))
	}
	service, err := anchorage.New(anchorage.Options{
		Store:  store,
		Token:  tokenValue,
		Peers:  splitList(*peers),
		Logger: logger,
		Client: client,
	})
	if err != nil {
		return err
	}

	passphrase := ""
	if *passphraseFile != "" {
		passphrase, err = readPassphrase(*passphraseFile)
		if err != nil {
			return err
		}
	}
	if *initStore {
		if passphrase == "" {
			return errors.New("--init requires --passphrase-file")
		}
		if _, err := service.Init(context.Background(), passphrase); err != nil {
			if !errors.Is(err, anchorage.ErrAlreadyInitialized) {
				return err
			}
			logger.Info("anchorage already initialized; continuing")
		}
	}
	if passphrase != "" {
		if _, err := service.CastOff(context.Background(), passphrase); err != nil {
			if errors.Is(err, anchorage.ErrNotInitialized) {
				return errors.New("the anchorage store is empty; rerun with --init or import a lifeboat")
			}
			return err
		}
	} else {
		logger.Warn("anchorage is moored; cast off over the API or restart with --passphrase-file")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(service.Status().Peers) > 0 && !service.Underway() {
		go towLoop(ctx, service, logger)
	}
	go reloadLoop(ctx, service, logger)

	server, err := anchorage.NewServer(service, tokenValue, logger)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Addr:              *listen,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	if *tlsCA != "" {
		pool, err := loadCAPool(*tlsCA)
		if err != nil {
			return err
		}
		httpServer.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}
	} else if *tlsCert != "" {
		httpServer.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	errCh := make(chan error, 1)
	go func() {
		if *tlsCert != "" {
			errCh <- httpServer.ListenAndServeTLS(*tlsCert, *tlsKey)
			return
		}
		errCh <- httpServer.ListenAndServe()
	}()
	logger.Info("anchorage listening", "addr", *listen, "tls", *tlsCert != "")

	select {
	case <-ctx.Done():
		logger.Info("anchorage shutting down")
		service.Moor()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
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

func reloadLoop(ctx context.Context, service *anchorage.Service, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		changed, err := service.Reload(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Warn("anchorage reload failed", "error", err)
		}
		if changed {
			logger.Info("anchorage picked up a peer rotation")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func towLoop(ctx context.Context, service *anchorage.Service, logger *slog.Logger) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		if service.Underway() {
			return
		}
		took, err := service.Tow(ctx)
		if took {
			return
		}
		if err != nil {
			logger.Debug("anchorage tow failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func anchorageStorePath(dataDir string) string {
	return filepath.Join(dataDir, "anchorage-keyset.json")
}

func splitKubeSecret(value string) (namespace, name string, err error) {
	parts := strings.Split(strings.TrimSpace(value), "/")
	switch len(parts) {
	case 1:
		return "", parts[0], nil
	case 2:
		return parts[0], parts[1], nil
	default:
		return "", "", errors.New("--kube-secret must be name or namespace/name")
	}
}

func resolveAnchorageToken(token, tokenFile string) (string, error) {
	value := strings.TrimSpace(token)
	if value == "" {
		value = strings.TrimSpace(os.Getenv("ANS_ANCHORAGE_TOKEN"))
	}
	if value == "" && tokenFile != "" {
		raw, err := os.ReadFile(tokenFile)
		if err != nil {
			return "", fmt.Errorf("read token file: %w", err)
		}
		value = strings.TrimSpace(string(raw))
	}
	if value == "" {
		return "", errors.New("a token is required: use --token, --token-file or ANS_ANCHORAGE_TOKEN")
	}
	return value, nil
}

func readPassphrase(path string) (string, error) {
	var raw []byte
	var err error
	if path == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return "", fmt.Errorf("read passphrase: %w", err)
	}
	value := strings.TrimRight(string(raw), "\r\n")
	if value == "" {
		return "", errors.New("passphrase file is empty")
	}
	return value, nil
}

func loadCAPool(path string) (*x509.CertPool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read CA bundle: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(raw) {
		return nil, errors.New("CA bundle contains no certificates")
	}
	return pool, nil
}

// anchorageHTTPClient trusts the configured CA and reuses the listener
// certificate as a client certificate for peer tow.
func anchorageHTTPClient(certFile, keyFile, caFile string) (*http.Client, error) {
	if caFile == "" && certFile == "" {
		return &http.Client{Timeout: 3 * time.Second}, nil
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		pool, err := loadCAPool(caFile)
		if err != nil {
			return nil, err
		}
		tlsConfig.RootCAs = pool
	}
	if certFile != "" {
		certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("load client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{certificate}
	}
	return &http.Client{
		Timeout:   3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tlsConfig},
	}, nil
}
