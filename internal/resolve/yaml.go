package resolve

import (
	"bytes"
	"strings"

	"gopkg.in/yaml.v3"
)

type document struct {
	raw       []byte
	annotated bool
	project   string
	env       string
}

// splitDocuments splits a YAML stream on `---` separator lines, keeping each
// separator at the start of the following chunk so joining the chunks with an
// empty string reproduces the input.
func splitDocuments(input []byte) [][]byte {
	var chunks [][]byte
	var current []byte
	for _, line := range bytes.SplitAfter(input, []byte("\n")) {
		if isDocSeparator(line) {
			if meaningful(current) {
				chunks = append(chunks, current)
			}
			current = append([]byte{}, line...)
			continue
		}
		current = append(current, line...)
	}
	if meaningful(current) {
		chunks = append(chunks, current)
	}
	return chunks
}

func meaningful(chunk []byte) bool {
	if isDocSeparator(chunk) {
		return false
	}
	if idx := bytes.IndexByte(chunk, '\n'); idx >= 0 && isDocSeparator(chunk[:idx+1]) {
		return len(bytes.TrimSpace(chunk[idx+1:])) > 0
	}
	return len(bytes.TrimSpace(chunk)) > 0
}

func isDocSeparator(line []byte) bool {
	trimmed := bytes.TrimRight(line, "\r\n")
	trimmed = bytes.TrimSpace(trimmed)
	return bytes.Equal(trimmed, []byte("---"))
}

func inspectDocument(raw []byte) (document, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return document{}, newError(CodeInvalidYAML, "invalid YAML: "+err.Error(), "")
	}
	if root.Kind == 0 {
		return document{raw: raw}, nil
	}
	node := &root
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	project := annotationProject(node)
	if project != "" && !validProject(project) {
		return document{}, newError(CodeInvalidReference, "invalid project in annotation", project)
	}
	env := annotationEnv(node)
	if env != "" && !validEnv(env) {
		return document{}, newError(CodeInvalidReference, "invalid environment in annotation", env)
	}
	if project != "" && env == "" {
		return document{}, newError(CodeInvalidReference, "environment annotation is required with the project annotation", "")
	}
	if err := checkKeys(node, project != ""); err != nil {
		return document{}, err
	}
	return document{raw: raw, annotated: project != "", project: project, env: env}, nil
}

func annotationEnv(node *yaml.Node) string {
	if node == nil || node.Kind != yaml.MappingNode {
		return ""
	}
	metadata := mapValue(node, "metadata")
	if metadata == nil || metadata.Kind != yaml.MappingNode {
		return ""
	}
	annotations := mapValue(metadata, "annotations")
	if annotations == nil || annotations.Kind != yaml.MappingNode {
		return ""
	}
	value := mapValue(annotations, EnvAnnotation)
	if value == nil || value.Kind != yaml.ScalarNode {
		return ""
	}
	return value.Value
}

func annotationProject(node *yaml.Node) string {
	if node == nil || node.Kind != yaml.MappingNode {
		return ""
	}
	metadata := mapValue(node, "metadata")
	if metadata == nil || metadata.Kind != yaml.MappingNode {
		return ""
	}
	annotations := mapValue(metadata, "annotations")
	if annotations == nil || annotations.Kind != yaml.MappingNode {
		return ""
	}
	value := mapValue(annotations, ProjectAnnotation)
	if value == nil || value.Kind != yaml.ScalarNode {
		return ""
	}
	return value.Value
}

func mapValue(node *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Kind == yaml.ScalarNode && node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func checkKeys(node *yaml.Node, annotated bool) error {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind == yaml.ScalarNode {
				if strings.Contains(key.Value, "ans:") {
					return newError(CodeInvalidReference, "reference in a mapping key", key.Value)
				}
				if annotated && genericInKey(key.Value) {
					return newError(CodeInvalidReference, "generic placeholder in a mapping key", key.Value)
				}
			}
			if err := checkKeys(key, annotated); err != nil {
				return err
			}
			if err := checkKeys(node.Content[i+1], annotated); err != nil {
				return err
			}
		}
		return nil
	}
	for _, child := range node.Content {
		if err := checkKeys(child, annotated); err != nil {
			return err
		}
	}
	return nil
}
