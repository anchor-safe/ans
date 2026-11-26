package backup

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestWriteDocumentRoundTrip(t *testing.T) {
	doc := validDocument()
	archive, err := WriteDocument(t.TempDir(), doc)
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	defer archive.Remove()

	if archive.Size <= 0 || len(archive.SHA256) != sha256.Size*2 {
		t.Fatalf("archive = %+v", archive)
	}
	info, err := os.Stat(archive.Path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions = %o", info.Mode().Perm())
	}
	raw, err := os.ReadFile(archive.Path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != archive.SHA256 {
		t.Fatal("archive checksum does not match the file")
	}

	file, err := os.Open(archive.Path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	defer gz.Close()
	var got Document
	if err := json.NewDecoder(gz).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(got, doc) {
		t.Fatalf("document mismatch:\n got %+v\nwant %+v", got, doc)
	}
}

func TestWriteDocumentRejectsInvalidAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	doc := validDocument()
	doc.Schema = 99
	if _, err := WriteDocument(dir, doc); err == nil {
		t.Fatal("expected validation error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("invalid archive left files: %v", entries)
	}
}

func TestArchiveRemove(t *testing.T) {
	archive, err := WriteDocument(t.TempDir(), validDocument())
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	if err := archive.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(archive.Path); !os.IsNotExist(err) {
		t.Fatalf("archive still exists: %v", err)
	}
}
