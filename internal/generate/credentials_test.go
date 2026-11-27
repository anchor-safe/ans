package generate

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeCredential(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestResolveCredentialsPrecedence(t *testing.T) {
	cases := []struct {
		name     string
		opts     CredentialOptions
		files    map[string]string
		wantUser string
		wantPass string
		wantErr  string
	}{
		{
			name: "explicit over type",
			opts: CredentialOptions{UsernameFile: "custom-user", PasswordFile: "custom-pass", Type: "NEXUS"},
			files: map[string]string{
				"custom-user":         "explicit-user",
				"custom-pass":         "explicit-pass",
				"NEXUS_HELM_USERNAME": "type-user",
				"NEXUS_HELM_PASSWORD": "type-pass",
			},
			wantUser: "explicit-user",
			wantPass: "explicit-pass",
		},
		{
			name: "type over defaults",
			opts: CredentialOptions{Type: "NEXUS"},
			files: map[string]string{
				"username":            "default-user",
				"password":            "default-pass",
				"NEXUS_HELM_USERNAME": "type-user",
				"NEXUS_HELM_PASSWORD": "type-pass",
			},
			wantUser: "type-user",
			wantPass: "type-pass",
		},
		{
			name:     "defaults",
			opts:     CredentialOptions{},
			files:    map[string]string{"username": "default-user", "password": "default-pass"},
			wantUser: "default-user",
			wantPass: "default-pass",
		},
		{
			name:     "single auto-detected pair",
			opts:     CredentialOptions{},
			files:    map[string]string{"PROD_HELM_USERNAME": "prod-user", "PROD_HELM_PASSWORD": "prod-pass"},
			wantUser: "prod-user",
			wantPass: "prod-pass",
		},
		{
			name:  "no credentials",
			opts:  CredentialOptions{},
			files: nil,
		},
		{
			name: "ambiguous pairs",
			opts: CredentialOptions{},
			files: map[string]string{
				"ONE_HELM_USERNAME": "u1", "ONE_HELM_PASSWORD": "p1",
				"TWO_HELM_USERNAME": "u2", "TWO_HELM_PASSWORD": "p2",
			},
			wantErr: "ambiguous",
		},
		{
			name:    "explicit missing password",
			opts:    CredentialOptions{UsernameFile: "user", PasswordFile: "pass"},
			files:   map[string]string{"user": "u"},
			wantErr: "missing",
		},
		{
			name:    "type missing pair",
			opts:    CredentialOptions{Type: "NEXUS"},
			files:   nil,
			wantErr: "missing",
		},
		{
			name:    "empty pair",
			opts:    CredentialOptions{},
			files:   map[string]string{"username": "", "password": ""},
			wantErr: "empty",
		},
		{
			name:    "incomplete defaults",
			opts:    CredentialOptions{},
			files:   map[string]string{"username": "u"},
			wantErr: "both username and password",
		},
		{
			name:    "path traversal",
			opts:    CredentialOptions{UsernameFile: "../user", PasswordFile: "pass"},
			files:   map[string]string{"pass": "p"},
			wantErr: "invalid credential file name",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tt.files {
				writeCredential(t, dir, name, content)
			}
			tt.opts.Dir = dir
			creds, err := ResolveCredentials(tt.opts)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveCredentials: %v", err)
			}
			if creds.Username != tt.wantUser || creds.Password != tt.wantPass {
				t.Fatalf("credentials = %q/%q, want %q/%q", creds.Username, creds.Password, tt.wantUser, tt.wantPass)
			}
		})
	}
}

func TestResolveCredentialsMissingDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	creds, err := ResolveCredentials(CredentialOptions{Dir: missing})
	if err != nil {
		t.Fatalf("ResolveCredentials without configured creds: %v", err)
	}
	if creds.Username != "" || creds.Password != "" {
		t.Fatalf("unexpected credentials: %+v", creds)
	}

	if _, err := ResolveCredentials(CredentialOptions{Dir: missing, Type: "NEXUS"}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("error = %v, want missing-directory error", err)
	}
	if _, err := ResolveCredentials(CredentialOptions{Type: "NEXUS"}); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("error = %v, want not-configured error", err)
	}
}

func TestResolveCredentialsTLS(t *testing.T) {
	dir := t.TempDir()
	writeCredential(t, dir, "ca.pem", "ca")
	writeCredential(t, dir, "cert.pem", "cert")
	writeCredential(t, dir, "key.pem", "key")

	creds, err := ResolveCredentials(CredentialOptions{
		Dir:                   dir,
		CAFile:                "ca.pem",
		CertFile:              "cert.pem",
		KeyFile:               "key.pem",
		InsecureSkipTLSVerify: true,
		PassCredentials:       true,
	})
	if err != nil {
		t.Fatalf("ResolveCredentials: %v", err)
	}
	if creds.CAFile != filepath.Join(dir, "ca.pem") || creds.CertFile != filepath.Join(dir, "cert.pem") || creds.KeyFile != filepath.Join(dir, "key.pem") {
		t.Fatalf("TLS paths = %+v", creds)
	}
	if !creds.InsecureSkipTLSVerify || !creds.PassCredentials {
		t.Fatalf("TLS flags = %+v", creds)
	}

	if _, err := ResolveCredentials(CredentialOptions{Dir: dir, CertFile: "cert.pem"}); err == nil || !strings.Contains(err.Error(), "configured together") {
		t.Fatalf("error = %v, want cert/key pairing error", err)
	}
	if _, err := ResolveCredentials(CredentialOptions{Dir: dir, CAFile: "missing.pem"}); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("error = %v, want missing-file error", err)
	}
}

func TestCredentialsArgs(t *testing.T) {
	got := Credentials{
		Username:              "user",
		Password:              "pass",
		CAFile:                "ca.pem",
		CertFile:              "cert.pem",
		KeyFile:               "key.pem",
		InsecureSkipTLSVerify: true,
		PassCredentials:       true,
	}.Args()
	want := []string{
		"--username", "user",
		"--password", "pass",
		"--ca-file", "ca.pem",
		"--cert-file", "cert.pem",
		"--key-file", "key.pem",
		"--insecure-skip-tls-verify",
		"--pass-credentials",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Args = %#v, want %#v", got, want)
	}
}

func TestValidCredentialName(t *testing.T) {
	valid := []string{"username", "password", "NEXUS_HELM_USERNAME", "ca.pem"}
	for _, name := range valid {
		if !validCredentialName(name) {
			t.Fatalf("%q should be valid", name)
		}
	}
	invalid := []string{"", ".", "..", "../user", "a/b", `a\b`}
	for _, name := range invalid {
		if validCredentialName(name) {
			t.Fatalf("%q should be invalid", name)
		}
	}
}
