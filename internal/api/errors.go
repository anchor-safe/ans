package api

import (
	"encoding/json"
	"net/http"
)

const (
	codeInvalidArgument   = "invalid_argument"
	codeInvalidReference  = "invalid_reference"
	codeTooManyRefs       = "too_many_refs"
	codeUnauthenticated   = "unauthenticated"
	codeNotFound          = "not_found"
	codePayloadTooLarge   = "payload_too_large"
	codeKeyUnavailable    = "key_unavailable"
	codeKeyMismatch       = "key_mismatch"
	codeCorrupt           = "corrupt"
	codeInternal          = "internal"
	codeNotReady          = "not_ready"
	codeForbidden         = "forbidden"
	codeConflict          = "conflict"
	codeEnvNotEmpty       = "env_not_empty"
	codeSchemaUnsupported = "schema_unsupported"
)

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string         `json:"code"`
	Message string         `json:"message,omitempty"`
	Details map[string]any `json:"details,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	writeJSON(w, status, errorEnvelope{Error: errorPayload{Code: code, Message: message, Details: details}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
