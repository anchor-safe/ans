package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CredentialOptions configures how Helm repository credentials are read from a
// mounted directory. All file names are resolved relative to Dir.
type CredentialOptions struct {
	Dir                   string
	Type                  string
	UsernameFile          string
	PasswordFile          string
	CAFile                string
	CertFile              string
	KeyFile               string
	InsecureSkipTLSVerify bool
	PassCredentials       bool
}

// Credentials is the resolved Helm repository credential set. Username and
// Password are populated only when their files exist and are non-empty.
type Credentials struct {
	Username              string
	Password              string
	CAFile                string
	CertFile              string
	KeyFile               string
	InsecureSkipTLSVerify bool
	PassCredentials       bool
}

// Args returns Helm chart-download flags. It includes secret values, so callers
// must never log the returned slice.
func (c Credentials) Args() []string {
	args := make([]string, 0, 10)
	if c.Username != "" {
		args = append(args, "--username", c.Username)
	}
	if c.Password != "" {
		args = append(args, "--password", c.Password)
	}
	if c.CAFile != "" {
		args = append(args, "--ca-file", c.CAFile)
	}
	if c.CertFile != "" {
		args = append(args, "--cert-file", c.CertFile)
	}
	if c.KeyFile != "" {
		args = append(args, "--key-file", c.KeyFile)
	}
	if c.InsecureSkipTLSVerify {
		args = append(args, "--insecure-skip-tls-verify")
	}
	if c.PassCredentials {
		args = append(args, "--pass-credentials")
	}
	return args
}

// ResolveCredentials resolves a username/password pair and optional TLS files
// from a mounted credentials directory. Explicit file names win over Type,
// which wins over the default username/password files; a single *_HELM_USERNAME
// pair is auto-detected when nothing is configured. Missing explicit credentials
// and ambiguous pairs fail closed.
func ResolveCredentials(opts CredentialOptions) (Credentials, error) {
	creds := Credentials{
		InsecureSkipTLSVerify: opts.InsecureSkipTLSVerify,
		PassCredentials:       opts.PassCredentials,
	}

	explicit := opts.UsernameFile != "" || opts.PasswordFile != ""
	tlsConfigured := opts.CAFile != "" || opts.CertFile != "" || opts.KeyFile != ""
	if opts.Dir == "" {
		if explicit || opts.Type != "" || tlsConfigured {
			return Credentials{}, fmt.Errorf("credentials directory is not configured")
		}
		return creds, nil
	}

	info, err := os.Stat(opts.Dir)
	switch {
	case err != nil && os.IsNotExist(err):
		if explicit || opts.Type != "" || tlsConfigured {
			return Credentials{}, fmt.Errorf("credentials directory %q does not exist", opts.Dir)
		}
		return creds, nil
	case err != nil:
		return Credentials{}, fmt.Errorf("stat credentials directory: %w", err)
	case !info.IsDir():
		return Credentials{}, fmt.Errorf("credentials path %q is not a directory", opts.Dir)
	}

	usernameFile, passwordFile, err := resolvePairFiles(opts, explicit)
	if err != nil {
		return Credentials{}, err
	}
	if usernameFile != "" {
		username, password, err := readCredentialPair(opts.Dir, usernameFile, passwordFile)
		if err != nil {
			return Credentials{}, err
		}
		creds.Username = username
		creds.Password = password
	}

	if opts.CAFile != "" {
		path, err := requireCredentialFile(opts.Dir, opts.CAFile)
		if err != nil {
			return Credentials{}, err
		}
		creds.CAFile = path
	}
	if (opts.CertFile == "") != (opts.KeyFile == "") {
		return Credentials{}, fmt.Errorf("helm client certificate and key files must be configured together")
	}
	if opts.CertFile != "" {
		certPath, err := requireCredentialFile(opts.Dir, opts.CertFile)
		if err != nil {
			return Credentials{}, err
		}
		keyPath, err := requireCredentialFile(opts.Dir, opts.KeyFile)
		if err != nil {
			return Credentials{}, err
		}
		creds.CertFile = certPath
		creds.KeyFile = keyPath
	}

	return creds, nil
}

func resolvePairFiles(opts CredentialOptions, explicit bool) (string, string, error) {
	switch {
	case explicit:
		if opts.UsernameFile == "" || opts.PasswordFile == "" {
			return "", "", fmt.Errorf("both username and password file names are required")
		}
		return opts.UsernameFile, opts.PasswordFile, nil
	case opts.Type != "":
		if !validCredentialName(opts.Type) {
			return "", "", fmt.Errorf("invalid credentials type %q", opts.Type)
		}
		return opts.Type + "_HELM_USERNAME", opts.Type + "_HELM_PASSWORD", nil
	}

	usernameExists, err := credentialFileExists(opts.Dir, "username")
	if err != nil {
		return "", "", err
	}
	passwordExists, err := credentialFileExists(opts.Dir, "password")
	if err != nil {
		return "", "", err
	}
	if usernameExists || passwordExists {
		if !usernameExists || !passwordExists {
			return "", "", fmt.Errorf("default credentials need both username and password files")
		}
		return "username", "password", nil
	}

	prefixes, err := credentialPrefixes(opts.Dir)
	if err != nil {
		return "", "", err
	}
	switch len(prefixes) {
	case 0:
		return "", "", nil
	case 1:
		return prefixes[0] + "_HELM_USERNAME", prefixes[0] + "_HELM_PASSWORD", nil
	default:
		return "", "", fmt.Errorf("ambiguous Helm credentials %q; set HELM_CREDENTIALS_TYPE or explicit file names", strings.Join(prefixes, ", "))
	}
}

func readCredentialPair(dir, usernameFile, passwordFile string) (string, string, error) {
	usernamePath, err := requireCredentialFile(dir, usernameFile)
	if err != nil {
		return "", "", err
	}
	passwordPath, err := requireCredentialFile(dir, passwordFile)
	if err != nil {
		return "", "", err
	}
	username, err := os.ReadFile(usernamePath)
	if err != nil {
		return "", "", fmt.Errorf("read username file: %w", err)
	}
	password, err := os.ReadFile(passwordPath)
	if err != nil {
		return "", "", fmt.Errorf("read password file: %w", err)
	}
	user := strings.TrimSpace(string(username))
	pass := strings.TrimSpace(string(password))
	if user == "" && pass == "" {
		return "", "", fmt.Errorf("credential files %q and %q are empty", usernameFile, passwordFile)
	}
	return user, pass, nil
}

func credentialPrefixes(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read credentials directory: %w", err)
	}
	const suffix = "_HELM_USERNAME"
	var prefixes []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, suffix) {
			continue
		}
		prefix := strings.TrimSuffix(name, suffix)
		if !validCredentialName(prefix) {
			continue
		}
		exists, err := credentialFileExists(dir, prefix+"_HELM_PASSWORD")
		if err != nil {
			return nil, err
		}
		if exists {
			prefixes = append(prefixes, prefix)
		}
	}
	sort.Strings(prefixes)
	return prefixes, nil
}

func requireCredentialFile(dir, name string) (string, error) {
	path, exists, err := credentialFilePath(dir, name)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", fmt.Errorf("credential file %q is missing", name)
	}
	return path, nil
}

func credentialFileExists(dir, name string) (bool, error) {
	_, exists, err := credentialFilePath(dir, name)
	return exists, err
}

func credentialFilePath(dir, name string) (string, bool, error) {
	if !validCredentialName(name) {
		return "", false, fmt.Errorf("invalid credential file name %q", name)
	}
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	switch {
	case err != nil && os.IsNotExist(err):
		return path, false, nil
	case err != nil:
		return "", false, fmt.Errorf("stat credential file %q: %w", name, err)
	case info.IsDir():
		return "", false, fmt.Errorf("credential file %q is a directory", name)
	default:
		return path, true, nil
	}
}

func validCredentialName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}
