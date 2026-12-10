package backup

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestS3RoundTrip(t *testing.T) {
	var (
		puts     = map[string][]byte{}
		putSSE   string
		requests []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		switch {
		case r.Method == http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read put: %v", err)
			}
			puts[strings.TrimPrefix(r.URL.Path, "/ans-backups/")] = body
			putSSE = r.Header.Get("X-Amz-Server-Side-Encryption")
			w.Header().Set("ETag", `"etag"`)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Query().Get("location") != "":
			_, _ = io.WriteString(w, `<LocationConstraint>us-east-1</LocationConstraint>`)
		case r.Method == http.MethodGet && r.URL.Query().Get("list-type") != "":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
<Name>ans-backups</Name><Prefix>prefix/</Prefix><KeyCount>1</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated>
<Contents><Key>prefix/object.json.gz</Key><LastModified>2026-01-01T00:00:00.000Z</LastModified><ETag>"etag"</ETag><Size>5</Size><StorageClass>STANDARD</StorageClass></Contents>
</ListBucketResult>`)
		case r.Method == http.MethodDelete:
			key := strings.TrimPrefix(r.URL.Path, "/ans-backups/")
			delete(puts, key)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet:
			w.Header().Set("Content-Length", "5")
			w.Header().Set("Last-Modified", "Thu, 01 Jan 2026 00:00:00 GMT")
			w.Header().Set("ETag", `"etag"`)
			_, _ = io.WriteString(w, "hello")
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusOK)
		default:
			http.Error(w, "unexpected", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client, err := NewS3(S3Options{
		Endpoint:  strings.TrimPrefix(server.URL, "http://"),
		Bucket:    "ans-backups",
		Region:    "us-east-1",
		AccessKey: "access",
		SecretKey: "secret",
		Secure:    false,
		PathStyle: true,
		SSE:       "AES256",
	})
	if err != nil {
		t.Fatalf("NewS3: %v", err)
	}
	ctx := context.Background()
	if err := client.Put(ctx, "prefix/object.json.gz", bytes.NewReader([]byte("hello")), 5, "application/gzip"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if putSSE != "AES256" {
		t.Fatalf("sse header = %q, requests = %v", putSSE, requests)
	}
	if !bytes.Contains(puts["prefix/object.json.gz"], []byte("hello")) {
		t.Fatalf("put body = %q", puts["prefix/object.json.gz"])
	}

	reader, err := client.Get(ctx, "prefix/object.json.gz")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read get: %v", err)
	}
	_ = reader.Close()
	if string(raw) != "hello" {
		t.Fatalf("get body = %q", raw)
	}

	objects, err := client.List(ctx, "prefix/")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(objects) != 1 || objects[0].Key != "prefix/object.json.gz" || objects[0].Size != 5 {
		t.Fatalf("objects = %+v", objects)
	}

	if err := client.Delete(ctx, "prefix/object.json.gz"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := puts["prefix/object.json.gz"]; ok {
		t.Fatal("object was not deleted")
	}
}

func TestS3InsecureTLS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("ETag", `"etag"`)
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method == http.MethodGet && r.URL.Query().Get("location") != "" {
			_, _ = io.WriteString(w, `<LocationConstraint>us-east-1</LocationConstraint>`)
			return
		}
		http.Error(w, "unexpected", http.StatusBadRequest)
	}))
	defer server.Close()
	endpoint := strings.TrimPrefix(server.URL, "https://")
	base := S3Options{
		Endpoint:  endpoint,
		Bucket:    "ans-backups",
		Region:    "us-east-1",
		AccessKey: "access",
		SecretKey: "secret",
		Secure:    true,
		PathStyle: true,
		SSE:       "none",
	}
	strict, err := NewS3(base)
	if err != nil {
		t.Fatalf("NewS3 strict: %v", err)
	}
	if err := strict.Put(context.Background(), "key", strings.NewReader("x"), 1, "text/plain"); err == nil {
		t.Fatal("self-signed TLS must fail without verification opt-in")
	}
	base.InsecureSkipVerify = true
	relaxed, err := NewS3(base)
	if err != nil {
		t.Fatalf("NewS3 relaxed: %v", err)
	}
	if err := relaxed.Put(context.Background(), "key", strings.NewReader("x"), 1, "text/plain"); err != nil {
		t.Fatalf("insecure opt-in failed: %v", err)
	}
}

func TestS3Validation(t *testing.T) {
	cases := []S3Options{
		{Bucket: "b", AccessKey: "a", SecretKey: "s"},
		{Endpoint: "e", AccessKey: "a", SecretKey: "s"},
		{Endpoint: "e", Bucket: "b", SecretKey: "s"},
		{Endpoint: "e", Bucket: "b", AccessKey: "a", SecretKey: "s", SSE: "aws:kms"},
		{Endpoint: "e", Bucket: "b", AccessKey: "a", SecretKey: "s", SSE: "zip"},
	}
	for _, opts := range cases {
		if _, err := NewS3(opts); err == nil {
			t.Fatalf("expected error for %+v", opts)
		}
	}
}
