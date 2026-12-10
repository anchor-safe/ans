package backup

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/minio/minio-go/v7/pkg/encrypt"
)

// Object is one object returned by List.
type Object struct {
	Key          string
	Size         int64
	LastModified time.Time
}

// ObjectStore is the S3-compatible surface used by the backup service.
type ObjectStore interface {
	Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	List(ctx context.Context, prefix string) ([]Object, error)
}

// S3Options configures an S3-compatible client.
type S3Options struct {
	Endpoint           string
	Bucket             string
	Region             string
	AccessKey          string
	SecretKey          string
	Secure             bool
	PathStyle          bool
	CAFile             string
	InsecureSkipVerify bool
	SSE                string
	KMSKey             string
	Timeout            time.Duration
}

// S3 is a thin ObjectStore over the MinIO S3-compatible client.
type S3 struct {
	client *minio.Client
	bucket string
	sse    encrypt.ServerSide
}

// NewS3 builds an S3-compatible client. It does not create or validate the
// bucket; startup validation and smoke checks cover that.
func NewS3(opts S3Options) (*S3, error) {
	if strings.TrimSpace(opts.Endpoint) == "" || strings.TrimSpace(opts.Bucket) == "" {
		return nil, fmt.Errorf("s3 endpoint and bucket are required")
	}
	if opts.AccessKey == "" || opts.SecretKey == "" {
		return nil, fmt.Errorf("s3 credentials are required")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if opts.Timeout > 0 {
		transport.ResponseHeaderTimeout = opts.Timeout
	}
	if opts.CAFile != "" || opts.InsecureSkipVerify {
		tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: opts.InsecureSkipVerify}
		if opts.CAFile != "" {
			pem, err := os.ReadFile(opts.CAFile)
			if err != nil {
				return nil, fmt.Errorf("read s3 CA: %w", err)
			}
			pool, err := x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(pem) {
				return nil, fmt.Errorf("s3 CA file contains no certificates")
			}
			tlsConfig.RootCAs = pool
		}
		transport.TLSClientConfig = tlsConfig
	}

	lookup := minio.BucketLookupPath
	if !opts.PathStyle {
		lookup = minio.BucketLookupAuto
	}
	client, err := minio.New(opts.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(opts.AccessKey, opts.SecretKey, ""),
		Secure:       opts.Secure,
		Region:       opts.Region,
		Transport:    transport,
		BucketLookup: lookup,
	})
	if err != nil {
		return nil, fmt.Errorf("create s3 client: %w", err)
	}

	var sse encrypt.ServerSide
	switch opts.SSE {
	case "", "none":
	case "AES256":
		sse = encrypt.NewSSE()
	case "aws:kms":
		if opts.KMSKey == "" {
			return nil, fmt.Errorf("s3 SSE-KMS requires a key id")
		}
		sse, err = encrypt.NewSSEKMS(opts.KMSKey, nil)
		if err != nil {
			return nil, fmt.Errorf("create s3 SSE-KMS: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported s3 SSE %q", opts.SSE)
	}
	return &S3{client: client, bucket: opts.Bucket, sse: sse}, nil
}

func (s *S3) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, reader, size, minio.PutObjectOptions{
		ContentType:          contentType,
		ServerSideEncryption: s.sse,
	})
	if err != nil {
		return fmt.Errorf("s3 put %s: %w", key, err)
	}
	return nil
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("s3 get %s: %w", key, err)
	}
	return object, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("s3 delete %s: %w", key, err)
	}
	return nil
}

func (s *S3) List(ctx context.Context, prefix string) ([]Object, error) {
	channel := s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true})
	var out []Object
	for object := range channel {
		if object.Err != nil {
			return nil, fmt.Errorf("s3 list %s: %w", prefix, object.Err)
		}
		out = append(out, Object{Key: object.Key, Size: object.Size, LastModified: object.LastModified})
	}
	return out, nil
}
