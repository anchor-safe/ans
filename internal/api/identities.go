package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
)

type identityView struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	Admin         bool                  `json:"admin"`
	DefaultViewer bool                  `json:"default_viewer"`
	Bindings      map[string]authz.Role `json:"bindings"`
	CreatedAt     time.Time             `json:"created_at"`
}

func viewOfIdentity(identity authz.Identity) identityView {
	bindings := identity.Bindings
	if bindings == nil {
		bindings = map[string]authz.Role{}
	}
	return identityView{
		ID:            identity.ID,
		Name:          identity.Name,
		Admin:         identity.Admin,
		DefaultViewer: identity.DefaultViewer,
		Bindings:      bindings,
		CreatedAt:     identity.CreatedAt,
	}
}

type identityRequest struct {
	Name          string                `json:"name"`
	Admin         bool                  `json:"admin"`
	DefaultViewer bool                  `json:"default_viewer"`
	Bindings      map[string]authz.Role `json:"bindings"`
}

func (s *Server) identityStore(w http.ResponseWriter) bool {
	if s.identities == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "identity store is unavailable", nil)
		return false
	}
	return true
}

func (s *Server) listIdentities(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_list") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	list, err := s.identities.ListIdentities(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	views := make([]identityView, 0, len(list))
	for _, identity := range list {
		views = append(views, viewOfIdentity(identity))
	}
	s.emit(r.Context(), audit.Event{Op: "identity_list", Decision: "allow"})
	writeJSON(w, http.StatusOK, map[string]any{"identities": views})
}

func (s *Server) createIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_create") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	var req identityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := authz.ValidateName(req.Name); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if err := authz.ValidateBindings(req.Bindings); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	id, err := authz.NewID()
	if err != nil {
		s.fail(w, err)
		return
	}
	secret, hash, err := authz.NewToken()
	if err != nil {
		s.fail(w, err)
		return
	}
	identity := authz.Identity{
		ID:            id,
		Name:          strings.TrimSpace(req.Name),
		Admin:         req.Admin,
		DefaultViewer: req.DefaultViewer && !req.Admin,
		Bindings:      req.Bindings,
		TokenHash:     hash,
		CreatedAt:     s.now().UTC(),
	}
	if err := s.identities.PutIdentity(r.Context(), identity); err != nil {
		if errors.Is(err, authz.ErrConflict) {
			writeError(w, http.StatusConflict, codeConflict, "token hash already exists", nil)
			return
		}
		s.fail(w, err)
		return
	}
	s.emit(r.Context(), audit.Event{Op: "identity_create", Decision: "allow"})
	writeJSON(w, http.StatusCreated, struct {
		identityView
		Token string `json:"token"`
	}{identityView: viewOfIdentity(identity), Token: secret})
}

func (s *Server) updateIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_update") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := s.identities.GetIdentity(r.Context(), id)
	if errors.Is(err, authz.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "identity not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	var req identityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := authz.ValidateName(req.Name); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if err := authz.ValidateBindings(req.Bindings); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	existing.Name = strings.TrimSpace(req.Name)
	existing.Admin = req.Admin
	existing.DefaultViewer = req.DefaultViewer && !req.Admin
	existing.Bindings = req.Bindings
	if err := s.identities.PutIdentity(r.Context(), existing); err != nil {
		s.fail(w, err)
		return
	}
	s.emit(r.Context(), audit.Event{Op: "identity_update", Decision: "allow"})
	writeJSON(w, http.StatusOK, viewOfIdentity(existing))
}

func (s *Server) deleteIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_delete") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if id == "root" {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "the root credential cannot be deleted", nil)
		return
	}
	if err := s.identities.DeleteIdentity(r.Context(), id); err != nil {
		if errors.Is(err, authz.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "identity not found", nil)
			return
		}
		s.fail(w, err)
		return
	}
	s.emit(r.Context(), audit.Event{Op: "identity_delete", Decision: "allow"})
	w.WriteHeader(http.StatusNoContent)
}
