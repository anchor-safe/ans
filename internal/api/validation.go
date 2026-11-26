package api

import (
	"errors"
	"net/http"

	"github.com/anchor-safe/ans/internal/model"
)

// requireProject writes a 400 response when the project name is invalid.
func requireProject(w http.ResponseWriter, project string) bool {
	if !model.ValidProject(project) {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid project name", nil)
		return false
	}
	return true
}

// requireProjectSecret validates the pair used by secret routes.
func requireProjectSecret(w http.ResponseWriter, project, secret string) bool {
	if !requireProject(w, project) {
		return false
	}
	if !model.ValidSecret(secret) {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid secret name", nil)
		return false
	}
	return true
}

// requireProjectSecretField validates the triple used by field routes.
func requireProjectSecretField(w http.ResponseWriter, project, secret, field string) bool {
	if !requireProjectSecret(w, project, secret) {
		return false
	}
	if !model.ValidField(field) {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid field name", nil)
		return false
	}
	return true
}

// requireValue validates a field value and writes the matching error response.
func requireValue(w http.ResponseWriter, value string) bool {
	err := model.ValidateValue(value)
	switch {
	case err == nil:
		return true
	case errors.Is(err, model.ErrValueTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "value exceeds the size limit", nil)
	default:
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "value must not be empty", nil)
	}
	return false
}

// writeStorageError maps persistence failures to API responses.
func (s *Server) writeStorageError(w http.ResponseWriter, err error) {
	if errors.Is(err, model.ErrDocumentTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "project document exceeds the size limit", nil)
		return
	}
	s.fail(w, err)
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "request body is too large", nil)
		return
	}
	writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid JSON body", nil)
}
