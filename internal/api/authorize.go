package api

import (
	"context"
	"net/http"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
)

// principalFrom returns the caller resolved by the authentication middleware.
func principalFrom(ctx context.Context) authz.Principal {
	principal, _ := ctx.Value(contextPrincipal).(authz.Principal)
	return principal
}

func (s *Server) requireView(w http.ResponseWriter, r *http.Request, op, project string) bool {
	if s.authorizer.View(principalFrom(r.Context()), project) {
		return true
	}
	s.emit(r.Context(), audit.Event{Op: op, Project: project, Decision: "deny"})
	writeError(w, http.StatusForbidden, codeForbidden, "access to this project is denied", nil)
	return false
}

func (s *Server) requireEditProject(w http.ResponseWriter, r *http.Request, op, project string) bool {
	if s.authorizer.Edit(principalFrom(r.Context()), project) {
		return true
	}
	s.emit(r.Context(), audit.Event{Op: op, Project: project, Decision: "deny"})
	writeError(w, http.StatusForbidden, codeForbidden, "write access to this project is denied", nil)
	return false
}

func (s *Server) requireViewEnv(w http.ResponseWriter, r *http.Request, op, project, env string) bool {
	if s.authorizer.ViewEnv(principalFrom(r.Context()), project, env) {
		return true
	}
	s.emit(r.Context(), audit.Event{Op: op, Project: project, Env: env, Decision: "deny"})
	writeError(w, http.StatusForbidden, codeForbidden, "access to this environment is denied", nil)
	return false
}

func (s *Server) requireEditEnv(w http.ResponseWriter, r *http.Request, op, project, env string) bool {
	if s.authorizer.EditEnv(principalFrom(r.Context()), project, env) {
		return true
	}
	s.emit(r.Context(), audit.Event{Op: op, Project: project, Env: env, Decision: "deny"})
	writeError(w, http.StatusForbidden, codeForbidden, "write access to this environment is denied", nil)
	return false
}

func (s *Server) requireViewSecret(w http.ResponseWriter, r *http.Request, op, project, env, secret string) bool {
	if s.authorizer.ViewSecret(principalFrom(r.Context()), project, env, secret) {
		return true
	}
	s.emit(r.Context(), audit.Event{Op: op, Project: project, Env: env, Secret: secret, Decision: "deny"})
	writeError(w, http.StatusForbidden, codeForbidden, "access to this secret is denied", nil)
	return false
}

func (s *Server) requireEditSecret(w http.ResponseWriter, r *http.Request, op, project, env, secret string) bool {
	if s.authorizer.EditSecret(principalFrom(r.Context()), project, env, secret) {
		return true
	}
	s.emit(r.Context(), audit.Event{Op: op, Project: project, Env: env, Secret: secret, Decision: "deny"})
	writeError(w, http.StatusForbidden, codeForbidden, "write access to this secret is denied", nil)
	return false
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request, op string) bool {
	if s.authorizer.Admin(principalFrom(r.Context())) {
		return true
	}
	s.emit(r.Context(), audit.Event{Op: op, Decision: "deny"})
	writeError(w, http.StatusForbidden, codeForbidden, "administrator role is required", nil)
	return false
}
