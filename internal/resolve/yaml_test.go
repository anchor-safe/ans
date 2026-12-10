package resolve

import (
	"bytes"
	"errors"
	"testing"
)

func TestSplitDocumentsPreservesInput(t *testing.T) {
	input := []byte("a: 1\n---\nb: 2\n---\nc: 3\n")
	chunks := splitDocuments(input)
	if len(chunks) != 3 {
		t.Fatalf("chunks = %d", len(chunks))
	}
	if got := bytes.Join(chunks, nil); !bytes.Equal(got, input) {
		t.Fatalf("join changed input:\n%q\n%q", got, input)
	}
}

func TestSplitDocumentsSkipsEmpty(t *testing.T) {
	if got := splitDocuments([]byte("\n---\n")); len(got) != 0 {
		t.Fatalf("chunks = %q", got)
	}
}

func TestAnnotationProject(t *testing.T) {
	raw := []byte("apiVersion: v1\nkind: Secret\nmetadata:\n  annotations:\n    anchor-safe.github.io/project: payments\n    anchor-safe.github.io/env: dev\ndata:\n  a: b\n")
	doc, err := inspectDocument(raw)
	if err != nil {
		t.Fatalf("inspectDocument: %v", err)
	}
	if !doc.annotated || doc.project != "payments" || doc.env != "dev" {
		t.Fatalf("document = %+v", doc)
	}
}

func TestAnnotationProjectInvalid(t *testing.T) {
	raw := []byte("metadata:\n  annotations:\n    anchor-safe.github.io/project: Payments\n")
	_, err := inspectDocument(raw)
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeInvalidReference {
		t.Fatalf("got %v", err)
	}
}

func TestCheckKeysRejectsReferences(t *testing.T) {
	raw := []byte("ans:p/dev/main#f: value\n")
	_, err := inspectDocument(raw)
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeInvalidReference {
		t.Fatalf("got %v", err)
	}
}

func TestCheckKeysRejectsGenericInAnnotatedDoc(t *testing.T) {
	raw := []byte("metadata:\n  annotations:\n    anchor-safe.github.io/project: payments\n<main#db-password>: x\n")
	_, err := inspectDocument(raw)
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeInvalidReference {
		t.Fatalf("got %v", err)
	}
}

func TestInvalidYAML(t *testing.T) {
	_, err := inspectDocument([]byte("a: [\n"))
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeInvalidYAML {
		t.Fatalf("got %v", err)
	}
}
