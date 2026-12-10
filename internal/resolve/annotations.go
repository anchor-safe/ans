package resolve

import "regexp"

// ProjectAnnotation names the resource annotation that enables generic
// `<secret#field>` tokens for the document that carries it.
const ProjectAnnotation = "anchor-safe.github.io/project"

// EnvAnnotation names the environment paired with ProjectAnnotation.
const EnvAnnotation = "anchor-safe.github.io/env"

var genericKeyPattern = regexp.MustCompile(`^<[a-z0-9][a-z0-9._-]{0,127}#[a-z0-9][a-z0-9._-]{0,127}(\|[^>]*)?>$`)

// parseGeneric parses `<secret#field>` or `<secret#field|op...>` starting at
// start. ok is false when the text does not match the generic form and must be
// left alone.
func parseGeneric(s []byte, start int, project, env string) (*Ref, int, bool, error) {
	j := start + 1
	secretStart := j
	for j < len(s) && isFieldChar(s[j]) {
		j++
	}
	secret := string(s[secretStart:j])
	if !validSecret(secret) || j >= len(s) || s[j] != '#' {
		return nil, 0, false, nil
	}
	j++
	fieldStart := j
	for j < len(s) && isFieldChar(s[j]) {
		j++
	}
	field := string(s[fieldStart:j])
	if !validField(field) {
		return nil, 0, false, nil
	}
	var ops []Op
	if j < len(s) && s[j] == '|' {
		parsed, next, err := parseOps(s, j)
		if err != nil {
			return nil, 0, false, err
		}
		ops = parsed
		j = next
	}
	if j >= len(s) || s[j] != '>' {
		return nil, 0, false, nil
	}
	return &Ref{Project: project, Env: env, Secret: secret, Field: field, Ops: ops}, j + 1, true, nil
}

func genericInKey(key string) bool { return genericKeyPattern.MatchString(key) }
