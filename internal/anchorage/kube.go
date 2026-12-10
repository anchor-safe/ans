package anchorage

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	secretKeyName      = "keyset"
	kubernetesToken    = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	kubernetesCA       = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
	kubernetesNS       = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"
	kubeBodyLimit      = 1 << 20
	kubeConflictRetry  = 3
	kubeRequestTimeout = 10 * time.Second
)

// KubeOptions configures the Kubernetes Secret store.
type KubeOptions struct {
	Namespace string
	Name      string
	BaseURL   string
	TokenFile string
	CAFile    string
	Client    *http.Client
}

// KubeStore keeps the envelope in one Kubernetes Secret, written with
// resourceVersion optimistic concurrency so replicas cannot silently overwrite
// a newer keyset.
type KubeStore struct {
	namespace string
	name      string
	baseURL   string
	tokenFile string
	client    *http.Client
	mu        sync.Mutex
}

type kubeSecret struct {
	APIVersion string            `json:"apiVersion"`
	Kind       string            `json:"kind"`
	Metadata   kubeMetadata      `json:"metadata"`
	Type       string            `json:"type,omitempty"`
	Data       map[string][]byte `json:"data"`
}

type kubeMetadata struct {
	Name            string `json:"name"`
	Namespace       string `json:"namespace,omitempty"`
	ResourceVersion string `json:"resourceVersion,omitempty"`
}

// NewKubeStore resolves in-cluster defaults and builds the client.
func NewKubeStore(opts KubeOptions) (*KubeStore, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return nil, errors.New("kubernetes secret name is required")
	}
	namespace := strings.TrimSpace(opts.Namespace)
	if namespace == "" {
		raw, err := os.ReadFile(kubernetesNS)
		if err != nil {
			return nil, errors.New("kubernetes namespace is required")
		}
		namespace = strings.TrimSpace(string(raw))
	}
	baseURL := strings.TrimSuffix(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
		if host == "" || port == "" {
			return nil, errors.New("kubernetes API address is unavailable")
		}
		baseURL = "https://" + host + ":" + port
	}
	tokenFile := opts.TokenFile
	if tokenFile == "" {
		tokenFile = kubernetesToken
	}
	client := opts.Client
	if client == nil {
		caFile := opts.CAFile
		if caFile == "" {
			caFile = kubernetesCA
		}
		tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
		if raw, err := os.ReadFile(caFile); err == nil {
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(raw) {
				return nil, errors.New("kubernetes CA bundle contains no certificates")
			}
			tlsConfig.RootCAs = pool
		}
		client = &http.Client{
			Timeout:   kubeRequestTimeout,
			Transport: &http.Transport{TLSClientConfig: tlsConfig},
		}
	}
	return &KubeStore{namespace: namespace, name: name, baseURL: baseURL, tokenFile: tokenFile, client: client}, nil
}

// Path reports the Secret location without exposing its contents.
func (k *KubeStore) Path() string {
	return k.namespace + "/" + k.name
}

// Load reads the envelope from the Secret.
func (k *KubeStore) Load() ([]byte, error) {
	secret, err := k.get()
	if errors.Is(err, errKubeNotFound) {
		return nil, ErrStoreEmpty
	}
	if err != nil {
		return nil, err
	}
	raw := secret.Data[secretKeyName]
	if len(raw) == 0 {
		return nil, ErrStoreEmpty
	}
	return raw, nil
}

// Exists reports whether the Secret exists with an envelope.
func (k *KubeStore) Exists() (bool, error) {
	secret, err := k.get()
	if errors.Is(err, errKubeNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return len(secret.Data[secretKeyName]) > 0, nil
}

// Save creates or updates the envelope with optimistic concurrency.
func (k *KubeStore) Save(raw []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	var lastErr error
	for attempt := 0; attempt < kubeConflictRetry; attempt++ {
		current, err := k.get()
		switch {
		case errors.Is(err, errKubeNotFound):
			if err := k.create(raw); err != nil {
				if errors.Is(err, errKubeConflict) {
					lastErr = err
					continue
				}
				return err
			}
			return nil
		case err != nil:
			return err
		default:
			if err := k.update(current.Metadata.ResourceVersion, raw); err != nil {
				if errors.Is(err, errKubeConflict) {
					lastErr = err
					continue
				}
				return err
			}
			return nil
		}
	}
	if lastErr == nil {
		lastErr = errors.New("kubernetes secret update conflicted")
	}
	return fmt.Errorf("save anchorage secret: %w", lastErr)
}

var (
	errKubeNotFound = errors.New("kubernetes secret not found")
	errKubeConflict = errors.New("kubernetes secret conflict")
)

func (k *KubeStore) create(raw []byte) error {
	body := kubeSecret{
		APIVersion: "v1",
		Kind:       "Secret",
		Metadata:   kubeMetadata{Name: k.name, Namespace: k.namespace},
		Type:       "Opaque",
		Data:       map[string][]byte{secretKeyName: raw},
	}
	status, err := k.do(http.MethodPost, k.collectionURL(), body)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		return errKubeConflict
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return fmt.Errorf("create kubernetes secret: HTTP %d", status)
	}
	return nil
}

func (k *KubeStore) update(resourceVersion string, raw []byte) error {
	body := kubeSecret{
		APIVersion: "v1",
		Kind:       "Secret",
		Metadata:   kubeMetadata{Name: k.name, Namespace: k.namespace, ResourceVersion: resourceVersion},
		Type:       "Opaque",
		Data:       map[string][]byte{secretKeyName: raw},
	}
	status, err := k.do(http.MethodPut, k.objectURL(), body)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		return errKubeConflict
	}
	if status != http.StatusOK {
		return fmt.Errorf("update kubernetes secret: HTTP %d", status)
	}
	return nil
}

func (k *KubeStore) get() (kubeSecret, error) {
	status, body, err := k.doRaw(http.MethodGet, k.objectURL(), nil)
	if err != nil {
		return kubeSecret{}, err
	}
	switch status {
	case http.StatusNotFound:
		return kubeSecret{}, errKubeNotFound
	case http.StatusOK:
	default:
		return kubeSecret{}, fmt.Errorf("read kubernetes secret: HTTP %d", status)
	}
	var secret kubeSecret
	if err := json.Unmarshal(body, &secret); err != nil {
		return kubeSecret{}, fmt.Errorf("decode kubernetes secret: %w", err)
	}
	return secret, nil
}

func (k *KubeStore) do(method, url string, payload any) (int, error) {
	var body []byte
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, err
		}
		body = raw
	}
	status, _, err := k.doRaw(method, url, body)
	return status, err
}

func (k *KubeStore) doRaw(method, url string, body []byte) (int, []byte, error) {
	token, err := os.ReadFile(k.tokenFile)
	if err != nil {
		return 0, nil, fmt.Errorf("read kubernetes token: %w", err)
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("kubernetes API: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, kubeBodyLimit))
	if err != nil {
		return 0, nil, fmt.Errorf("read kubernetes response: %w", err)
	}
	return resp.StatusCode, raw, nil
}

func (k *KubeStore) objectURL() string {
	return k.baseURL + "/api/v1/namespaces/" + k.namespace + "/secrets/" + k.name
}

func (k *KubeStore) collectionURL() string {
	return k.baseURL + "/api/v1/namespaces/" + k.namespace + "/secrets"
}
