package resolve

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Apply runs ops on value from left to right.
func Apply(value string, ops []Op) (string, error) {
	var err error
	for _, op := range ops {
		value, err = applyOne(value, op)
		if err != nil {
			return "", err
		}
	}
	return value, nil
}

func applyOne(value string, op Op) (string, error) {
	switch op.Name {
	case "b64":
		return base64.StdEncoding.EncodeToString([]byte(value)), nil
	case "url":
		return url.PathEscape(value), nil
	case "json":
		raw, err := json.Marshal(value)
		if err != nil {
			return "", newError(CodeInvalidOpArgument, "cannot JSON-escape the value", op.Name)
		}
		return string(raw[1 : len(raw)-1]), nil
	case "int":
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return "", newError(CodeInvalidOpArgument, "value is not a base-10 integer", op.Name)
		}
		return strconv.FormatInt(n, 10), nil
	case "float":
		f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return "", newError(CodeInvalidOpArgument, "value is not a number", op.Name)
		}
		return strconv.FormatFloat(f, 'g', -1, 64), nil
	case "bool":
		b, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return "", newError(CodeInvalidOpArgument, "value is not a boolean", op.Name)
		}
		return strconv.FormatBool(b), nil
	case "sha256sum":
		sum := sha256.Sum256([]byte(value))
		return hex.EncodeToString(sum[:]), nil
	case "jsonParse":
		var buf bytes.Buffer
		if err := json.Compact(&buf, []byte(value)); err != nil {
			return "", newError(CodeInvalidOpArgument, "value is not valid JSON", op.Name)
		}
		return buf.String(), nil
	case "jsonPath":
		var root any
		if err := json.Unmarshal([]byte(value), &root); err != nil {
			return "", newError(CodeInvalidOpArgument, "value is not valid JSON", op.Name)
		}
		return evalPath(root, op.Arg, op.Name)
	case "yamlPath":
		var root any
		if err := yaml.Unmarshal([]byte(value), &root); err != nil {
			return "", newError(CodeInvalidOpArgument, "value is not valid YAML", op.Name)
		}
		return evalPath(root, op.Arg, op.Name)
	case "split":
		parts := strings.Split(value, op.Arg)
		if op.Selector < 0 || op.Selector >= len(parts) {
			return "", &Error{
				Code:    CodeIndexOutOfRange,
				Message: fmt.Sprintf("index %d out of range for %d elements", op.Selector, len(parts)),
				Ref:     op.Name,
			}
		}
		return parts[op.Selector], nil
	default:
		return "", newError(CodeUnsupportedOp, "unsupported operation", op.Name)
	}
}

func evalPath(root any, expr, opName string) (string, error) {
	expr = strings.TrimPrefix(strings.TrimSpace(expr), ".")
	if expr == "" {
		return stringify(root, opName)
	}
	current := root
	for _, part := range strings.Split(expr, ".") {
		switch node := current.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return "", newError(CodeInvalidOpArgument, "path segment not found: "+part, opName)
			}
			current = next
		case map[any]any:
			next, ok := node[part]
			if !ok {
				return "", newError(CodeInvalidOpArgument, "path segment not found: "+part, opName)
			}
			current = next
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(node) {
				return "", newError(CodeInvalidOpArgument, "invalid array index: "+part, opName)
			}
			current = node[idx]
		default:
			return "", newError(CodeInvalidOpArgument, "path does not apply to this value", opName)
		}
	}
	return stringify(current, opName)
}

func stringify(v any, opName string) (string, error) {
	switch value := v.(type) {
	case nil:
		return "", newError(CodeInvalidOpArgument, "path resolved to null", opName)
	case string:
		return value, nil
	case bool:
		return strconv.FormatBool(value), nil
	case int:
		return strconv.Itoa(value), nil
	case int64:
		return strconv.FormatInt(value, 10), nil
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64), nil
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return "", newError(CodeInvalidOpArgument, "value cannot be rendered as text", opName)
		}
		return string(raw), nil
	}
}
