// Package client is the typed HTTP client used by the CLI and the Argo CD
// config management plugin.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Error is an API error response.
type Error struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s (%s, HTTP %d)", e.Message, e.Code, e.Status)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Code, e.Status)
}

// IsNotFound reports whether err is a 404 API error.
func IsNotFound(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

// IsUnauthenticated reports whether err is a 401 API error.
func IsUnauthenticated(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized
}

// Ref is one project/environment/secret/field reference.
type Ref struct {
	Project string
	Env     string
	Secret  string
	Field   string
}

// Key returns the canonical wire key for a reference.
func (r Ref) Key() string { return r.Project + "/" + r.Env + "/" + r.Secret + "#" + r.Field }

// ProjectEnvSummary is one visible environment in a project listing.
type ProjectEnvSummary struct {
	Name        string `json:"name"`
	SecretCount int    `json:"secret_count"`
}

// ProjectSummary is a value-free project listing entry.
type ProjectSummary struct {
	Name        string              `json:"name"`
	Revision    uint64              `json:"revision"`
	EnvCount    int                 `json:"env_count"`
	SecretCount int                 `json:"secret_count"`
	Envs        []ProjectEnvSummary `json:"envs"`
}

// SecretSummary is value-free metadata for one secret.
type SecretSummary struct {
	Revision  uint64   `json:"revision"`
	UpdatedAt string   `json:"updated_at"`
	Fields    []string `json:"fields"`
}

// Env is one project environment with secret metadata only.
type Env struct {
	Description string                   `json:"description,omitempty"`
	CreatedAt   string                   `json:"created_at"`
	Secrets     map[string]SecretSummary `json:"secrets"`
}

// Project is project metadata: environments, secret names and field names.
type Project struct {
	Name     string
	Revision uint64
	Envs     map[string]Env
}

// Secret is one revealed secret with all its field values.
type Secret struct {
	Project         string
	Env             string
	Secret          string
	Revision        uint64
	ProjectRevision uint64
	Fields          map[string]string
}

// Client talks to an Anchor Safe backend.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// New validates the backend URL and returns a client.
func New(base, token string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid backend URL %q", base)
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	return &Client{
		base:  u.String(),
		token: token,
		http:  &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// CreateProject allocates an empty project.
func (c *Client) CreateProject(ctx context.Context, project string) (uint64, error) {
	var out struct {
		Revision uint64 `json:"revision"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/projects", map[string]string{"name": project}, &out); err != nil {
		return 0, err
	}
	return out.Revision, nil
}

// DeleteProject removes a project and every environment it owns.
func (c *Client) DeleteProject(ctx context.Context, project string) error {
	return c.do(ctx, http.MethodDelete, "/v1/projects/"+url.PathEscape(project), nil, nil)
}

// CreateEnv allocates an environment in a project.
func (c *Client) CreateEnv(ctx context.Context, project, env, description string) (uint64, error) {
	var out struct {
		Revision uint64 `json:"revision"`
	}
	body := map[string]string{"name": env}
	if description != "" {
		body["description"] = description
	}
	path := "/v1/projects/" + url.PathEscape(project) + "/envs"
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return 0, err
	}
	return out.Revision, nil
}

// DeleteEnv removes an empty environment.
func (c *Client) DeleteEnv(ctx context.Context, project, env string) error {
	return c.do(ctx, http.MethodDelete, "/v1/projects/"+url.PathEscape(project)+"/envs/"+url.PathEscape(env), nil, nil)
}

// ListProjects returns project summaries without values.
func (c *Client) ListProjects(ctx context.Context) ([]ProjectSummary, error) {
	var out struct {
		Projects []ProjectSummary `json:"projects"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/projects", nil, &out); err != nil {
		return nil, err
	}
	return out.Projects, nil
}

// GetProject returns environment and secret metadata without values.
func (c *Client) GetProject(ctx context.Context, project string) (Project, error) {
	var out struct {
		Project  string         `json:"project"`
		Revision uint64         `json:"revision"`
		Envs     map[string]Env `json:"envs"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/projects/"+url.PathEscape(project), nil, &out); err != nil {
		return Project{}, err
	}
	return Project{Name: out.Project, Revision: out.Revision, Envs: out.Envs}, nil
}

// CreateSecret allocates an empty secret in an environment.
func (c *Client) CreateSecret(ctx context.Context, project, env, secret string) (uint64, uint64, error) {
	var out struct {
		Revision        uint64 `json:"revision"`
		ProjectRevision uint64 `json:"project_revision"`
	}
	path := "/v1/projects/" + url.PathEscape(project) + "/envs/" + url.PathEscape(env) + "/secrets"
	if err := c.do(ctx, http.MethodPost, path, map[string]string{"name": secret}, &out); err != nil {
		return 0, 0, err
	}
	return out.Revision, out.ProjectRevision, nil
}

// GetSecret reveals all fields of one secret.
func (c *Client) GetSecret(ctx context.Context, project, env, secret string) (Secret, error) {
	var out struct {
		Project         string            `json:"project"`
		Env             string            `json:"env"`
		Secret          string            `json:"secret"`
		Revision        uint64            `json:"revision"`
		ProjectRevision uint64            `json:"project_revision"`
		Fields          map[string]string `json:"fields"`
	}
	if err := c.do(ctx, http.MethodGet, secretPath(project, env, secret), nil, &out); err != nil {
		return Secret{}, err
	}
	return Secret{Project: out.Project, Env: out.Env, Secret: out.Secret, Revision: out.Revision, ProjectRevision: out.ProjectRevision, Fields: out.Fields}, nil
}

// PutSecret atomically replaces all fields of a secret.
func (c *Client) PutSecret(ctx context.Context, project, env, secret string, ifRevision uint64, fields map[string]string) (uint64, uint64, error) {
	var out struct {
		ProjectRevision uint64 `json:"project_revision"`
		SecretRevision  uint64 `json:"secret_revision"`
	}
	body := map[string]any{"if_revision": ifRevision, "fields": fields}
	if err := c.do(ctx, http.MethodPut, secretPath(project, env, secret), body, &out); err != nil {
		return 0, 0, err
	}
	return out.ProjectRevision, out.SecretRevision, nil
}

// DeleteSecret removes a secret and all its fields.
func (c *Client) DeleteSecret(ctx context.Context, project, env, secret string) error {
	return c.do(ctx, http.MethodDelete, secretPath(project, env, secret), nil, nil)
}

// PutField stores one value.
func (c *Client) PutField(ctx context.Context, project, env, secret, field, value string) (uint64, uint64, error) {
	var out struct {
		ProjectRevision uint64 `json:"project_revision"`
		SecretRevision  uint64 `json:"secret_revision"`
	}
	if err := c.do(ctx, http.MethodPut, fieldPath(project, env, secret, field), map[string]string{"value": value}, &out); err != nil {
		return 0, 0, err
	}
	return out.ProjectRevision, out.SecretRevision, nil
}

// GetField reveals one field.
func (c *Client) GetField(ctx context.Context, project, env, secret, field string) (string, uint64, error) {
	var out struct {
		Value    string `json:"value"`
		Revision uint64 `json:"revision"`
	}
	if err := c.do(ctx, http.MethodGet, fieldPath(project, env, secret, field), nil, &out); err != nil {
		return "", 0, err
	}
	return out.Value, out.Revision, nil
}

// DeleteField removes one field.
func (c *Client) DeleteField(ctx context.Context, project, env, secret, field string) error {
	return c.do(ctx, http.MethodDelete, fieldPath(project, env, secret, field), nil, nil)
}

// Resolve returns all requested values or an error listing the missing ones.
func (c *Client) Resolve(ctx context.Context, refs []Ref) (map[string]string, error) {
	body := struct {
		Refs []wireRef `json:"refs"`
	}{Refs: make([]wireRef, 0, len(refs))}
	for _, ref := range refs {
		body.Refs = append(body.Refs, wireRef(ref))
	}
	var out struct {
		Values map[string]string `json:"values"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/resolve", body, &out); err != nil {
		return nil, err
	}
	return out.Values, nil
}

type wireRef struct {
	Project string `json:"project"`
	Env     string `json:"env"`
	Secret  string `json:"secret"`
	Field   string `json:"field"`
}

// Check validates references without returning their values. It returns nil
// only when every reference exists and is visible to the token.
func (c *Client) Check(ctx context.Context, refs []Ref) error {
	body := struct {
		Refs []wireRef `json:"refs"`
	}{Refs: make([]wireRef, 0, len(refs))}
	for _, ref := range refs {
		body.Refs = append(body.Refs, wireRef(ref))
	}
	return c.do(ctx, http.MethodPost, "/v1/check", body, nil)
}

// Usage identifies one consumer of a secret without carrying values.
type Usage struct {
	Kind           string   `json:"kind"`
	Namespace      string   `json:"namespace,omitempty"`
	Name           string   `json:"name"`
	Project        string   `json:"project,omitempty"`
	SourceRepo     string   `json:"source_repo,omitempty"`
	SourcePath     string   `json:"source_path,omitempty"`
	SourceRevision string   `json:"source_revision,omitempty"`
	Owner          string   `json:"owner,omitempty"`
	RegisteredBy   string   `json:"registered_by,omitempty"`
	UpdatedAt      string   `json:"updated_at,omitempty"`
	Refs           []string `json:"refs"`
}

// SecretRefs returns usages of one secret filtered to that secret.
func (c *Client) SecretRefs(ctx context.Context, project, env, secret string) ([]Usage, error) {
	var out struct {
		Usages []Usage `json:"usages"`
	}
	path := secretPath(project, env, secret) + "/refs"
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Usages, nil
}

// UpsertUsage registers or replaces one usage record. Empty refs clear it.
func (c *Client) UpsertUsage(ctx context.Context, usage Usage) error {
	refs := usage.Refs
	if refs == nil {
		refs = []string{}
	}
	body := struct {
		Kind           string   `json:"kind"`
		Namespace      string   `json:"namespace,omitempty"`
		Name           string   `json:"name"`
		Project        string   `json:"project,omitempty"`
		SourceRepo     string   `json:"source_repo,omitempty"`
		SourcePath     string   `json:"source_path,omitempty"`
		SourceRevision string   `json:"source_revision,omitempty"`
		Owner          string   `json:"owner,omitempty"`
		Refs           []string `json:"refs"`
	}{
		Kind:           usage.Kind,
		Namespace:      usage.Namespace,
		Name:           usage.Name,
		Project:        usage.Project,
		SourceRepo:     usage.SourceRepo,
		SourcePath:     usage.SourcePath,
		SourceRevision: usage.SourceRevision,
		Owner:          usage.Owner,
		Refs:           refs,
	}
	return c.do(ctx, http.MethodPost, "/v1/usages", body, nil)
}

// CopySecretResult is the target secret returned by a server-side copy.
type CopySecretResult struct {
	Project         string `json:"project"`
	Env             string `json:"env"`
	Secret          string `json:"secret"`
	Revision        uint64 `json:"revision"`
	ProjectRevision uint64 `json:"project_revision"`
}

// CopySecret clones all fields of a secret to another environment/name inside
// the same project.
func (c *Client) CopySecret(ctx context.Context, project, env, secret, targetEnv, targetSecret string, overwrite bool) (CopySecretResult, error) {
	body := struct {
		TargetEnv    string `json:"target_env"`
		TargetSecret string `json:"target_secret"`
		Overwrite    bool   `json:"overwrite"`
	}{TargetEnv: targetEnv, TargetSecret: targetSecret, Overwrite: overwrite}
	var out CopySecretResult
	if err := c.do(ctx, http.MethodPost, secretPath(project, env, secret)+"/copy", body, &out); err != nil {
		return CopySecretResult{}, err
	}
	return out, nil
}

// ApplicationRef identifies one Argo CD application source and its refs.
type ApplicationRef struct {
	Name      string
	Namespace string
	Project   string
	Repo      string
	Path      string
	Revision  string
	Refs      []string
}

// RegisterApplicationRefs replaces the reference set for one application
// source. Empty refs clear the source. The endpoint carries no values.
func (c *Client) RegisterApplicationRefs(ctx context.Context, app ApplicationRef) error {
	refs := app.Refs
	if refs == nil {
		refs = []string{}
	}
	body := struct {
		Application struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
			Project   string `json:"project"`
			Source    struct {
				Repo     string `json:"repo"`
				Path     string `json:"path"`
				Revision string `json:"revision"`
			} `json:"source"`
		} `json:"application"`
		Refs []string `json:"refs"`
	}{}
	body.Application.Name = app.Name
	body.Application.Namespace = app.Namespace
	body.Application.Project = app.Project
	body.Application.Source.Repo = app.Repo
	body.Application.Source.Path = app.Path
	body.Application.Source.Revision = app.Revision
	body.Refs = refs
	return c.do(ctx, http.MethodPost, "/v1/applications/refs", body, nil)
}

// ClusterMember is one Raft member in the read-only cluster view.
type ClusterMember struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	Voter   bool   `json:"voter"`
	Leader  bool   `json:"leader"`
}

// ClusterStatus is the value-free cluster view.
type ClusterStatus struct {
	ClusterID    string          `json:"cluster_id"`
	StoreID      string          `json:"store_id"`
	Leader       *string         `json:"leader"`
	Term         uint64          `json:"term"`
	AppliedIndex uint64          `json:"applied_index"`
	Members      []ClusterMember `json:"members"`
}

// ClusterStatus returns the read-only cluster view.
func (c *Client) ClusterStatus(ctx context.Context) (ClusterStatus, error) {
	var out ClusterStatus
	if err := c.do(ctx, http.MethodGet, "/v1/cluster", nil, &out); err != nil {
		return ClusterStatus{}, err
	}
	return out, nil
}

// AddVoter adds one Raft voter. catchingUp is true when the API committed the
// configuration but did not wait for data catch-up.
func (c *Client) AddVoter(ctx context.Context, id, address, apiURL string) (bool, error) {
	body := struct {
		ID      string `json:"id"`
		Address string `json:"address"`
		APIURL  string `json:"api_url,omitempty"`
	}{ID: id, Address: address, APIURL: apiURL}
	var out struct {
		Added      bool `json:"added"`
		CatchingUp bool `json:"catching_up"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/cluster/voters", body, &out); err != nil {
		return false, err
	}
	return out.CatchingUp, nil
}

// RemoveVoter removes a confirmed-dead voter.
func (c *Client) RemoveVoter(ctx context.Context, id string, dead bool) error {
	body := struct {
		Dead bool `json:"dead"`
	}{Dead: dead}
	return c.do(ctx, http.MethodPost, "/v1/cluster/voters/"+url.PathEscape(id)+"/remove", body, nil)
}

// TransferLeader moves leadership to a current voter.
func (c *Client) TransferLeader(ctx context.Context, id string) error {
	body := struct {
		ID string `json:"id"`
	}{ID: id}
	return c.do(ctx, http.MethodPost, "/v1/cluster/leader-transfer", body, nil)
}

func secretPath(project, env, secret string) string {
	return "/v1/projects/" + url.PathEscape(project) + "/envs/" + url.PathEscape(env) + "/secrets/" + url.PathEscape(secret)
}

func fieldPath(project, env, secret, field string) string {
	return secretPath(project, env, secret) + "/fields/" + url.PathEscape(field)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call backend: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return decodeError(resp)
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func decodeError(resp *http.Response) error {
	var envelope struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil || envelope.Error.Code == "" {
		return &Error{Status: resp.StatusCode, Code: "internal", Message: http.StatusText(resp.StatusCode)}
	}
	return &Error{
		Status:  resp.StatusCode,
		Code:    envelope.Error.Code,
		Message: envelope.Error.Message,
		Details: envelope.Error.Details,
	}
}
