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

// requireEnv writes a 400 response when the environment name is invalid.
func requireEnv(w http.ResponseWriter, env string) bool {
	if !model.ValidEnv(env) {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid environment name", nil)
		return false
	}
	return true
}

// requireProjectEnv validates the project/environment pair.
func requireProjectEnv(w http.ResponseWriter, project, env string) bool {
	if !requireProject(w, project) {
		return false
	}
	return requireEnv(w, env)
}

// requireProjectEnvSecret validates the triple used by secret routes.
func requireProjectEnvSecret(w http.ResponseWriter, project, env, secret string) bool {
	if !requireProjectEnv(w, project, env) {
		return false
	}
	if !model.ValidSecret(secret) {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid secret name", nil)
		return false
	}
	return true
}

// requireProjectEnvSecretField validates the quadruple used by field routes.
func requireProjectEnvSecretField(w http.ResponseWriter, project, env, secret, field string) bool {
	if !requireProjectEnvSecret(w, project, env, secret) {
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

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "request body is too large", nil)
		return
	}
	writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid JSON body", nil)
}
