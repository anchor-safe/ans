package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

func runKey(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: ans-backend key rotate|info")
	}
	switch args[0] {
	case "rotate":
		return runKeyRotate(args[1:])
	case "info":
		return runKeyInfo(args[1:])
	case "retire":
		return runKeyRetire(args[1:])
	default:
		return fmt.Errorf("unknown key command %q", args[0])
	}
}

func runKeyRotate(args []string) error {
	fs := pflag.NewFlagSet("ans-backend key rotate", pflag.ContinueOnError)
	keyFile := fs.String("key-file", "", "current keyset file")
	out := fs.String("out", "", "write the rotated keyset here (default: replace key-file)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyFile == "" {
		return errors.New("--key-file is required")
	}
	oldID, newID, err := crypto.RotateFile(*keyFile, *out)
	if err != nil {
		return err
	}
	target := *keyFile
	if *out != "" {
		target = *out
	}
	fmt.Fprintf(os.Stdout, "rotated keyset %s: primary %d -> %d\n", target, oldID, newID)
	return nil
}

func runKeyInfo(args []string) error {
	fs := pflag.NewFlagSet("ans-backend key info", pflag.ContinueOnError)
	keyFile := fs.String("key-file", "", "keyset file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyFile == "" {
		return errors.New("--key-file is required")
	}
	ring, err := crypto.Load(*keyFile)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "primary_key_id: %d\n", ring.PrimaryKeyID())
	fmt.Fprint(os.Stdout, "key_ids:")
	for _, id := range ring.KeyIDs() {
		fmt.Fprintf(os.Stdout, " %d", id)
	}
	fmt.Fprintln(os.Stdout)
	return nil
}

func runKeyRetire(args []string) error {
	fs := pflag.NewFlagSet("ans-backend key retire", pflag.ContinueOnError)
	keyFile := fs.String("key-file", "", "keyset file")
	keyID := fs.Uint32("key-id", 0, "non-primary key ID to retire")
	dataDir := fs.String("data-dir", "", "stopped backend data directory")
	force := fs.Bool("force", false, "skip the backup inventory check")
	s3Endpoint := fs.String("s3-endpoint", "", "backup S3 endpoint host[:port]")
	s3Bucket := fs.String("s3-bucket", "", "backup S3 bucket")
	s3Prefix := fs.String("s3-prefix", "ans-backups", "backup object prefix")
	s3Region := fs.String("s3-region", "us-east-1", "backup S3 region")
	s3Secure := fs.Bool("s3-secure", true, "backup S3 TLS")
	s3PathStyle := fs.Bool("s3-path-style", true, "backup S3 path-style addressing")
	s3SSE := fs.String("s3-sse", "AES256", "backup S3 SSE mode")
	s3KMSKey := fs.String("s3-kms-key", "", "backup S3 KMS key")
	s3CAFile := fs.String("s3-ca-file", "", "backup S3 CA bundle")
	s3Insecure := fs.Bool("s3-insecure-skip-verify", false, "skip backup S3 TLS verification")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyFile == "" || *keyID == 0 || *dataDir == "" {
		return errors.New("--key-file, --key-id and --data-dir are required")
	}
	ring, err := crypto.Load(*keyFile)
	if err != nil {
		return err
	}
	if *keyID == ring.PrimaryKeyID() {
		return errors.New("refusing to retire the primary key")
	}

	live, err := liveKeyIDs(*dataDir)
	if err != nil {
		return fmt.Errorf("scan live data: %w", err)
	}
	if _, used := live[*keyID]; used {
		return fmt.Errorf("key %d is still used by live records", *keyID)
	}

	checked := false
	if *s3Endpoint != "" || *s3Bucket != "" {
		if *s3Endpoint == "" || *s3Bucket == "" {
			return errors.New("--s3-endpoint and --s3-bucket must be set together")
		}
		client, err := backup.NewS3(backup.S3Options{
			Endpoint:           *s3Endpoint,
			Bucket:             *s3Bucket,
			Region:             *s3Region,
			AccessKey:          os.Getenv("ANS_BACKUP_S3_ACCESS_KEY"),
			SecretKey:          os.Getenv("ANS_BACKUP_S3_SECRET_KEY"),
			Secure:             *s3Secure,
			PathStyle:          *s3PathStyle,
			SSE:                *s3SSE,
			KMSKey:             *s3KMSKey,
			CAFile:             *s3CAFile,
			InsecureSkipVerify: *s3Insecure,
		})
		if err != nil {
			return err
		}
		if err := backupUsesKey(client, *s3Prefix, *keyID, *force); err != nil {
			return err
		}
		checked = true
	}
	if !checked && !*force {
		return errors.New("backup inventory was not checked; pass --force only after confirming no backup uses the key")
	}
	if *force {
		fmt.Fprintf(os.Stderr, "warning: retiring key %d without a complete backup inventory\n", *keyID)
	}
	if err := crypto.RetireKey(*keyFile, *keyID); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "retired key %d from %s\n", *keyID, *keyFile)
	return nil
}

func liveKeyIDs(dataDir string) (map[uint32]struct{}, error) {
	store, err := bbolt.Open(dataDir)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	doc, err := store.ExportDocument(context.Background())
	if err != nil {
		return nil, err
	}
	used := map[uint32]struct{}{}
	for _, record := range doc.Projects {
		id, ok := crypto.CiphertextKeyID(record.Ciphertext)
		if !ok {
			return nil, errors.New("cannot determine key id for a project record")
		}
		used[id] = struct{}{}
	}
	for _, record := range doc.Secrets {
		id, ok := crypto.CiphertextKeyID(record.Ciphertext)
		if !ok {
			return nil, errors.New("cannot determine key id for a secret record")
		}
		used[id] = struct{}{}
	}
	return used, nil
}

func backupUsesKey(client *backup.S3, prefix string, keyID uint32, force bool) error {
	objects, err := client.List(context.Background(), strings.Trim(prefix, "/")+"/")
	if err != nil {
		return err
	}
	for _, object := range objects {
		if !strings.HasSuffix(object.Key, ".manifest.json") {
			continue
		}
		reader, err := client.Get(context.Background(), object.Key)
		if err != nil {
			return err
		}
		var manifest backup.Manifest
		decodeErr := json.NewDecoder(reader).Decode(&manifest)
		_ = reader.Close()
		if decodeErr != nil {
			return fmt.Errorf("decode %s: %w", object.Key, decodeErr)
		}
		if err := manifest.Validate(); err != nil {
			return fmt.Errorf("validate %s: %w", object.Key, err)
		}
		if len(manifest.KeyIDs) == 0 {
			if force {
				continue
			}
			return fmt.Errorf("backup %s has no key_ids; refusing to retire without --force", object.Key)
		}
		for _, id := range manifest.KeyIDs {
			if id == keyID {
				return fmt.Errorf("key %d is still used by backup %s", keyID, object.Key)
			}
		}
	}
	return nil
}
