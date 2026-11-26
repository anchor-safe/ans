package api

import (
	"errors"
	"net/http"

	"github.com/anchor-safe/ans/internal/model"
)

// requireNames writes a 400 response when the project or field name is invalid.
// An empty field skips the field check, for project-level routes.
func requireNames(w http.ResponseWriter, project, field string) bool {
	if !model.ValidProject(project) {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid project name", nil)
		return false
	}
	if field != "" && !model.ValidField(field) {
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
