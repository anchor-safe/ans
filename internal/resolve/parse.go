// Package resolve turns `ans:<project>/<secret>#<field>` references and
// annotation-scoped `<secret#field>` tokens into values using one batch call to
// a backend.
package resolve

import (
	"bytes"
	"regexp"
	"strconv"
)

// Op is one operation applied to a resolved value.
type Op struct {
	Name     string
	Arg      string
	HasArg   bool
	Selector int
	HasSel   bool
}

// Ref is one project/environment/secret/field reference with its operations.
type Ref struct {
	Project string
	Env     string
	Secret  string
	Field   string
	Ops     []Op
}

// Key is the batch identity of a reference: operations are applied per
// occurrence, so they are not part of the key.
func (r Ref) Key() string { return r.Project + "/" + r.Env + "/" + r.Secret + "#" + r.Field }

type token struct {
	start, end int
	literal    string
	ref        *Ref
}

var (
	projectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)
	envPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)
	secretPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
	fieldPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

func validProject(s string) bool { return projectPattern.MatchString(s) }
func validEnv(s string) bool     { return envPattern.MatchString(s) }
func validSecret(s string) bool  { return secretPattern.MatchString(s) }
func validField(s string) bool   { return fieldPattern.MatchString(s) }

func isProjectChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-'
}

func isFieldChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

func isOpChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// scanText finds references, annotation-scoped generic tokens and escapes in s.
func scanText(s []byte, annotated bool, project, env string) ([]token, error) {
	var out []token
	for i := 0; i < len(s); {
		switch {
		case s[i] == '\\' && bytes.HasPrefix(s[i+1:], []byte("<ans:")):
			out = append(out, token{start: i, end: i + 6, literal: "<ans:"})
			i += 6
		case s[i] == '\\' && bytes.HasPrefix(s[i+1:], []byte("ans:")):
			out = append(out, token{start: i, end: i + 5, literal: "ans:"})
			i += 5
		case s[i] == '\\' && annotated && i+1 < len(s) && s[i+1] == '<':
			out = append(out, token{start: i, end: i + 2, literal: "<"})
			i += 2
		case s[i] == '<' && bytes.HasPrefix(s[i+1:], []byte("ans:")):
			ref, end, err := parseReference(s, i+1)
			if err != nil {
				return nil, err
			}
			if end >= len(s) || s[end] != '>' {
				return nil, newError(CodeInvalidReference, "reference is missing '>'", tokenExcerpt(s, i))
			}
			out = append(out, token{start: i, end: end + 1, ref: ref})
			i = end + 1
		case bytes.HasPrefix(s[i:], []byte("ans:")):
			ref, end, err := parseReference(s, i)
			if err != nil {
				return nil, err
			}
			out = append(out, token{start: i, end: end, ref: ref})
			i = end
		case annotated && s[i] == '<':
			ref, end, ok, err := parseGeneric(s, i, project, env)
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, token{start: i, end: end, ref: ref})
				i = end
			} else {
				i++
			}
		default:
			i++
		}
	}
	return out, nil
}

func parseReference(s []byte, start int) (*Ref, int, error) {
	j := start + 4
	projectStart := j
	for j < len(s) && isProjectChar(s[j]) {
		j++
	}
	project := string(s[projectStart:j])
	if !validProject(project) {
		return nil, 0, newError(CodeInvalidReference, "invalid project in reference", tokenExcerpt(s, start))
	}
	if j >= len(s) || s[j] != '/' {
		return nil, 0, newError(CodeInvalidReference, "reference is missing '/' after the project", tokenExcerpt(s, start))
	}
	j++
	envStart := j
	for j < len(s) && isProjectChar(s[j]) {
		j++
	}
	env := string(s[envStart:j])
	if !validEnv(env) {
		return nil, 0, newError(CodeInvalidReference, "invalid environment in reference", tokenExcerpt(s, start))
	}
	if j >= len(s) || s[j] != '/' {
		return nil, 0, newError(CodeInvalidReference, "reference is missing '/' after the environment", tokenExcerpt(s, start))
	}
	j++
	secretStart := j
	for j < len(s) && isFieldChar(s[j]) {
		j++
	}
	secret := string(s[secretStart:j])
	if !validSecret(secret) {
		return nil, 0, newError(CodeInvalidReference, "invalid secret in reference", tokenExcerpt(s, start))
	}
	if j >= len(s) || s[j] != '#' {
		return nil, 0, newError(CodeInvalidReference, "reference is missing '#' after the secret", tokenExcerpt(s, start))
	}
	j++
	fieldStart := j
	for j < len(s) && isFieldChar(s[j]) {
		j++
	}
	field := string(s[fieldStart:j])
	if !validField(field) {
		return nil, 0, newError(CodeInvalidReference, "invalid field in reference", tokenExcerpt(s, start))
	}
	ops, end, err := parseOps(s, j)
	if err != nil {
		return nil, 0, err
	}
	return &Ref{Project: project, Env: env, Secret: secret, Field: field, Ops: ops}, end, nil
}

func parseOps(s []byte, j int) ([]Op, int, error) {
	var ops []Op
	for j < len(s) && s[j] == '|' {
		j++
		nameStart := j
		for j < len(s) && isOpChar(s[j]) {
			j++
		}
		name := string(s[nameStart:j])
		if name == "" {
			return nil, 0, newError(CodeInvalidOpArgument, "empty operation name", "")
		}
		op := Op{Name: name}
		if j < len(s) && s[j] == '(' {
			arg, next, err := parseArg(s, j)
			if err != nil {
				return nil, 0, err
			}
			op.Arg = arg
			op.HasArg = true
			j = next
		}
		if j < len(s) && s[j] == '.' {
			k := j + 1
			for k < len(s) && isDigit(s[k]) {
				k++
			}
			if k == j+1 {
				return nil, 0, newError(CodeInvalidOpArgument, "empty selector", name)
			}
			n, err := strconv.Atoi(string(s[j+1 : k]))
			if err != nil {
				return nil, 0, newError(CodeInvalidOpArgument, "invalid selector", name)
			}
			op.Selector = n
			op.HasSel = true
			j = k
		}
		if err := validateOp(op); err != nil {
			return nil, 0, err
		}
		ops = append(ops, op)
	}
	return ops, j, nil
}

func parseArg(s []byte, j int) (string, int, error) {
	j++ // skip '('
	var b bytes.Buffer
	for j < len(s) {
		switch s[j] {
		case '\\':
			if j+1 < len(s) {
				b.WriteByte(s[j+1])
				j += 2
				continue
			}
			b.WriteByte(s[j])
			j++
		case ')':
			return b.String(), j + 1, nil
		default:
			b.WriteByte(s[j])
			j++
		}
	}
	return "", 0, newError(CodeInvalidOpArgument, "unbalanced operation argument", "")
}

func validateOp(op Op) error {
	switch op.Name {
	case "b64", "url", "json", "int", "float", "bool", "sha256sum", "jsonParse":
		if op.HasArg {
			return newError(CodeInvalidOpArgument, "operation takes no argument", op.Name)
		}
		if op.HasSel {
			return newError(CodeInvalidOpArgument, "operation takes no selector", op.Name)
		}
	case "jsonPath", "yamlPath":
		if !op.HasArg || op.Arg == "" {
			return newError(CodeInvalidOpArgument, "operation requires a path expression", op.Name)
		}
		if op.HasSel {
			return newError(CodeInvalidOpArgument, "operation takes no selector", op.Name)
		}
	case "split":
		if !op.HasArg || op.Arg == "" {
			return newError(CodeInvalidOpArgument, "split requires a non-empty separator", op.Name)
		}
		if !op.HasSel {
			return newError(CodeInvalidOpArgument, "split requires an index selector", op.Name)
		}
	default:
		return newError(CodeUnsupportedOp, "unsupported operation", op.Name)
	}
	return nil
}

func tokenExcerpt(s []byte, start int) string {
	end := start + 4
	for end < len(s) && end-start < 48 && s[end] != ' ' && s[end] != '\n' && s[end] != '"' && s[end] != '\'' {
		end++
	}
	return string(s[start:end])
}
