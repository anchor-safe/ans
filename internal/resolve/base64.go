package resolve

import (
	"bytes"
	"encoding/base64"
	"regexp"
	"strings"
	"unicode/utf8"
)

// base64Run matches a plausible base64 blob. It only acts as a candidate: the
// decoded text must still contain an `ans:` reference.
var base64Run = regexp.MustCompile(`[A-Za-z0-9+/]{16,}={0,2}`)

type b64Candidate struct {
	start, end int
	decoded    string
}

func base64Candidates(s []byte) []b64Candidate {
	var out []b64Candidate
	for _, loc := range base64Run.FindAllIndex(s, -1) {
		raw := string(s[loc[0]:loc[1]])
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(raw, "="))
		}
		if err != nil || !utf8.Valid(decoded) || !bytes.Contains(decoded, []byte("ans:")) {
			continue
		}
		out = append(out, b64Candidate{start: loc[0], end: loc[1], decoded: string(decoded)})
	}
	return out
}

func collectBase64Refs(s []byte) ([]Ref, error) {
	var refs []Ref
	for _, candidate := range base64Candidates(s) {
		tokens, err := scanText([]byte(candidate.decoded), false, "", "")
		if err != nil {
			return nil, err
		}
		for _, token := range tokens {
			if token.ref != nil {
				refs = append(refs, *token.ref)
			}
		}
	}
	return refs, nil
}

func applyBase64(s []byte, values map[string]string) ([]byte, error) {
	var out bytes.Buffer
	last := 0
	for _, candidate := range base64Candidates(s) {
		out.Write(s[last:candidate.start])
		substituted, err := applyText([]byte(candidate.decoded), false, "", "", values)
		if err != nil {
			return nil, err
		}
		out.WriteString(base64.StdEncoding.EncodeToString(substituted))
		last = candidate.end
	}
	out.Write(s[last:])
	return out.Bytes(), nil
}
