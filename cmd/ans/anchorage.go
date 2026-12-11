package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/keyescrow"
)

type anchorageBackupStatus struct {
	LastAt    time.Time `json:"last_at"`
	LastError string    `json:"last_error"`
}

type anchorageStatus struct {
	State        string                 `json:"state"`
	Initialized  bool                   `json:"initialized"`
	Version      uint64                 `json:"version"`
	PrimaryKeyID uint32                 `json:"primary_key_id"`
	KeyIDs       []uint32               `json:"key_ids"`
	Peers        []string               `json:"peers"`
	UpdatedAt    time.Time              `json:"updated_at"`
	Backup       *anchorageBackupStatus `json:"backup,omitempty"`
}

type anchorageError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newAnchorageCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "anchorage",
		Short: "Operate the Anchorage keyset custody service",
		Long: "Anchorage keeps the master keyset encrypted at rest and serves it only\n" +
			"while underway. Point --backend at the Anchorage service, not the value API.",
	}
	cmd.AddCommand(
		newAnchorageStatusCommand(g),
		newAnchorageCastOffCommand(g),
		newAnchorageMoorCommand(g),
		newAnchorageLifeboatCommand(g),
		newAnchorageRecoverCommand(g),
		newAnchorageKeysetCommand(g),
		newAnchorageReplaceCommand(g),
	)
	return cmd
}

func newAnchorageStatusCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show moored/underway state and keyset version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := anchorageCall(g, http.MethodGet, "/v1/anchorage/status", nil)
			if err != nil {
				return err
			}
			printAnchorageStatus(status)
			return nil
		},
	}
}

func newAnchorageCastOffCommand(g *globals) *cobra.Command {
	passphraseFile := ""
	initStore := false
	cmd := &cobra.Command{
		Use:   "cast-off",
		Short: "Load the keyset and start serving it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			passphrase, err := readAnchoragePassphrase(passphraseFile)
			if err != nil {
				return err
			}
			body := map[string]any{"passphrase": passphrase, "init": initStore}
			status, err := anchorageCall(g, http.MethodPost, "/v1/anchorage/cast-off", body)
			if err != nil {
				return err
			}
			printAnchorageStatus(status)
			return nil
		},
	}
	cmd.Flags().StringVar(&passphraseFile, "passphrase-file", "", "passphrase file; omit to read stdin")
	cmd.Flags().BoolVar(&initStore, "init", false, "create the keyset when the store is empty")
	return cmd
}

func newAnchorageKeysetCommand(g *globals) *cobra.Command {
	out := ""
	cmd := &cobra.Command{
		Use:   "keyset",
		Short: "Export the raw keyset for offline rotation",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			body, err := anchorageRaw(g, http.MethodGet, "/v1/anchorage/keyset", nil)
			if err != nil {
				return err
			}
			if out == "" {
				_, err = os.Stdout.Write(body)
				return err
			}
			if err := os.WriteFile(out, body, 0o600); err != nil {
				return fmt.Errorf("write keyset: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "keyset written to %s\n", out)
			return nil
		},
	}
	cmd.Flags().StringVar(&out, "out", "", "output file (default: stdout); mode 0600")
	return cmd
}

func newAnchorageReplaceCommand(g *globals) *cobra.Command {
	in := ""
	cmd := &cobra.Command{
		Use:   "replace",
		Short: "Replace the keyset with a rotated one",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if in == "" {
				return errors.New("--in is required")
			}
			body, err := os.ReadFile(in)
			if err != nil {
				return fmt.Errorf("read keyset: %w", err)
			}
			raw, err := anchorageRawWithType(g, http.MethodPut, "/v1/anchorage/keyset", bytes.NewReader(body), "application/octet-stream")
			if err != nil {
				return err
			}
			var status anchorageStatus
			if err := json.Unmarshal(raw, &status); err != nil {
				return fmt.Errorf("decode anchorage response: %w", err)
			}
			printAnchorageStatus(status)
			return nil
		},
	}
	cmd.Flags().StringVar(&in, "in", "", "rotated keyset file")
	return cmd
}

func newAnchorageMoorCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "moor",
		Short: "Drop the keyset from memory",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := anchorageCall(g, http.MethodPost, "/v1/anchorage/moor", nil)
			if err != nil {
				return err
			}
			printAnchorageStatus(status)
			return nil
		},
	}
}

func newAnchorageLifeboatCommand(g *globals) *cobra.Command {
	recipient := ""
	out := ""
	cmd := &cobra.Command{
		Use:   "lifeboat",
		Short: "Export the keyset as an age-encrypted recovery copy",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(recipient) == "" {
				return errors.New("--recipient is required")
			}
			path := "/v1/anchorage/lifeboat?recipient=" + strings.TrimSpace(recipient)
			body, err := anchorageRaw(g, http.MethodGet, path, nil)
			if err != nil {
				return err
			}
			if out == "" {
				_, err = os.Stdout.Write(body)
				return err
			}
			if err := os.WriteFile(out, body, 0o600); err != nil {
				return fmt.Errorf("write lifeboat: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "lifeboat written to %s\n", out)
			return nil
		},
	}
	cmd.Flags().StringVar(&recipient, "recipient", "", "age X25519 recipient")
	cmd.Flags().StringVar(&out, "out", "", "output file (default: stdout)")
	return cmd
}

func newAnchorageRecoverCommand(g *globals) *cobra.Command {
	lifeboat := ""
	identity := ""
	passphraseFile := ""
	cmd := &cobra.Command{
		Use:   "recover",
		Short: "Import a lifeboat with a new passphrase",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if lifeboat == "" || identity == "" {
				return errors.New("--lifeboat and --identity are required")
			}
			ciphertext, err := os.ReadFile(lifeboat)
			if err != nil {
				return fmt.Errorf("read lifeboat: %w", err)
			}
			keyset, err := keyescrow.UnwrapBytes(ciphertext, identity, "")
			if err != nil {
				return err
			}
			defer wipeBytes(keyset)
			passphrase, err := readAnchoragePassphrase(passphraseFile)
			if err != nil {
				return err
			}
			body := map[string]any{"passphrase": passphrase, "keyset": keyset}
			status, err := anchorageCall(g, http.MethodPost, "/v1/anchorage/import", body)
			if err != nil {
				return err
			}
			printAnchorageStatus(status)
			return nil
		},
	}
	cmd.Flags().StringVar(&lifeboat, "lifeboat", "", "age-encrypted recovery file")
	cmd.Flags().StringVar(&identity, "identity", "", "age identity file")
	cmd.Flags().StringVar(&passphraseFile, "passphrase-file", "", "new passphrase file; omit to read stdin")
	return cmd
}

func readAnchoragePassphrase(path string) (string, error) {
	var raw []byte
	var err error
	if path == "" || path == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return "", fmt.Errorf("read passphrase: %w", err)
	}
	value := strings.TrimRight(string(raw), "\r\n")
	if value == "" {
		return "", errors.New("a passphrase is required")
	}
	return value, nil
}

func anchorageCall(g *globals, method, path string, body any) (anchorageStatus, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return anchorageStatus{}, err
		}
		reader = bytes.NewReader(raw)
	}
	raw, err := anchorageRaw(g, method, path, reader)
	if err != nil {
		return anchorageStatus{}, err
	}
	var status anchorageStatus
	if err := json.Unmarshal(raw, &status); err != nil {
		return anchorageStatus{}, fmt.Errorf("decode anchorage response: %w", err)
	}
	return status, nil
}

func anchorageRaw(g *globals, method, path string, body io.Reader) ([]byte, error) {
	return anchorageRawWithType(g, method, path, body, "application/json")
}

func anchorageRawWithType(g *globals, method, path string, body io.Reader, contentType string) ([]byte, error) {
	resolved, err := g.resolve()
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(method, strings.TrimSuffix(resolved.Backend, "/")+path, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+resolved.Token)
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		var payload anchorageError
		_ = json.Unmarshal(raw, &payload)
		if payload.Error.Message != "" {
			return nil, fmt.Errorf("%s: %s", payload.Error.Code, payload.Error.Message)
		}
		return nil, fmt.Errorf("anchorage returned HTTP %d", response.StatusCode)
	}
	return raw, nil
}

func printAnchorageStatus(status anchorageStatus) {
	fmt.Printf("state: %s\n", status.State)
	fmt.Printf("initialized: %t\n", status.Initialized)
	fmt.Printf("version: %d\n", status.Version)
	if status.PrimaryKeyID != 0 {
		fmt.Printf("primary key: %d\n", status.PrimaryKeyID)
	}
	if len(status.KeyIDs) > 0 {
		fmt.Printf("key ids: %v\n", status.KeyIDs)
	}
	if len(status.Peers) > 0 {
		fmt.Printf("peers: %s\n", strings.Join(status.Peers, ", "))
	}
	if !status.UpdatedAt.IsZero() {
		fmt.Printf("updated: %s\n", status.UpdatedAt.UTC().Format(time.RFC3339))
	}
	if status.Backup != nil {
		if status.Backup.LastError != "" {
			fmt.Printf("backup: error: %s\n", status.Backup.LastError)
		} else if !status.Backup.LastAt.IsZero() {
			fmt.Printf("backup: %s\n", status.Backup.LastAt.UTC().Format(time.RFC3339))
		}
	}
}

func wipeBytes(data []byte) {
	for i := range data {
		data[i] = 0
	}
}
