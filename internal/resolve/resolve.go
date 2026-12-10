package resolve

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
)

// Error codes are part of the filter contract.
const (
	CodeInvalidReference   = "invalid_reference"
	CodeUnsupportedOp      = "unsupported_op"
	CodeInvalidOpArgument  = "invalid_op_argument"
	CodeIndexOutOfRange    = "index_out_of_range"
	CodeTooManyReferences  = "too_many_references"
	CodeReferenceNotFound  = "reference_not_found"
	CodeForbidden          = "forbidden"
	CodeUnauthenticated    = "unauthenticated"
	CodeBackendUnavailable = "backend_unavailable"
	CodeInvalidYAML        = "invalid_yaml"
)

// DefaultMaxRefs mirrors the backend batch limit.
const DefaultMaxRefs = 256

// Error is a render failure with a machine-readable code.
type Error struct {
	Code      string
	Message   string
	Ref       string
	Missing   []string
	Forbidden []string
}

func (e *Error) Error() string {
	msg := e.Code
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.Ref != "" {
		msg += " (" + e.Ref + ")"
	}
	if len(e.Missing) > 0 {
		msg += " missing " + fmt.Sprint(e.Missing)
	}
	if len(e.Forbidden) > 0 {
		msg += " forbidden " + fmt.Sprint(e.Forbidden)
	}
	return msg
}

func newError(code, message, ref string) *Error {
	return &Error{Code: code, Message: message, Ref: ref}
}

// Backend resolves a batch of references in one call.
type Backend interface {
	Resolve(ctx context.Context, refs []Ref) (map[string]string, error)
}

// Resolver substitutes references in a YAML stream.
type Resolver struct {
	Backend Backend
	MaxRefs int
}

// Collect returns the distinct references in input without resolving them.
// It lets the CMP plugin register references before a backend call, so a
// missing field can still trigger a later refresh.
func Collect(input []byte) ([]Ref, error) {
	docs, err := inspectStream(input)
	if err != nil {
		return nil, err
	}
	return collectRefs(docs)
}

// Process resolves every reference in input and returns the transformed stream.
// On any failure it returns nil and a typed error, so callers never emit a
// partially resolved document.
func (r *Resolver) Process(ctx context.Context, input []byte) ([]byte, error) {
	if r.Backend == nil {
		return nil, errors.New("resolve: backend is required")
	}
	docs, err := inspectStream(input)
	if err != nil {
		return nil, err
	}
	refs, err := collectRefs(docs)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	if len(refs) > 0 {
		maxRefs := r.MaxRefs
		if maxRefs <= 0 {
			maxRefs = DefaultMaxRefs
		}
		if len(refs) > maxRefs {
			return nil, &Error{
				Code:    CodeTooManyReferences,
				Message: fmt.Sprintf("%d distinct references exceed the limit of %d", len(refs), maxRefs),
			}
		}

		values, err = r.Backend.Resolve(ctx, refs)
		if err != nil {
			var typed *Error
			if errors.As(err, &typed) {
				return nil, typed
			}
			return nil, &Error{Code: CodeBackendUnavailable, Message: err.Error()}
		}
		var missing []string
		for _, ref := range refs {
			if _, ok := values[ref.Key()]; !ok {
				missing = append(missing, ref.Key())
			}
		}
		if len(missing) > 0 {
			return nil, &Error{Code: CodeReferenceNotFound, Message: "one or more references were not resolved", Missing: missing}
		}
	}

	var out bytes.Buffer
	for i, doc := range docs {
		substituted, err := applyBase64(doc.raw, values)
		if err != nil {
			return nil, fmt.Errorf("document %d: %w", i+1, err)
		}
		substituted, err = applyText(substituted, doc.annotated, doc.project, doc.env, values)
		if err != nil {
			return nil, fmt.Errorf("document %d: %w", i+1, err)
		}
		out.Write(substituted)
	}
	return out.Bytes(), nil
}

func inspectStream(input []byte) ([]document, error) {
	chunks := splitDocuments(input)
	docs := make([]document, 0, len(chunks))
	for i, chunk := range chunks {
		doc, err := inspectDocument(chunk)
		if err != nil {
			return nil, fmt.Errorf("document %d: %w", i+1, err)
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

func collectRefs(docs []document) ([]Ref, error) {
	seen := make(map[string]Ref)
	add := func(ref Ref) {
		if _, ok := seen[ref.Key()]; !ok {
			seen[ref.Key()] = Ref{Project: ref.Project, Env: ref.Env, Secret: ref.Secret, Field: ref.Field}
		}
	}
	for _, doc := range docs {
		tokens, err := scanText(doc.raw, doc.annotated, doc.project, doc.env)
		if err != nil {
			return nil, err
		}
		for _, token := range tokens {
			if token.ref != nil {
				add(*token.ref)
			}
		}
		fromBase64, err := collectBase64Refs(doc.raw)
		if err != nil {
			return nil, err
		}
		for _, ref := range fromBase64 {
			add(ref)
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	refs := make([]Ref, 0, len(keys))
	for _, key := range keys {
		refs = append(refs, seen[key])
	}
	return refs, nil
}

func applyText(s []byte, annotated bool, project, env string, values map[string]string) ([]byte, error) {
	tokens, err := scanText(s, annotated, project, env)
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return s, nil
	}
	var out bytes.Buffer
	last := 0
	for _, token := range tokens {
		out.Write(s[last:token.start])
		if token.ref == nil {
			out.WriteString(token.literal)
			last = token.end
			continue
		}
		value, ok := values[token.ref.Key()]
		if !ok {
			return nil, &Error{Code: CodeReferenceNotFound, Message: "reference was not resolved", Ref: token.ref.Key()}
		}
		substituted, err := Apply(value, token.ref.Ops)
		if err != nil {
			return nil, err
		}
		out.WriteString(substituted)
		last = token.end
	}
	out.Write(s[last:])
	return out.Bytes(), nil
}
