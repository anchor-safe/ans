package api

import (
	"net/http"

	"github.com/anchor-safe/ans/internal/authz"
)

type meResponse struct {
	Name               string                `json:"name"`
	Root               bool                  `json:"root"`
	Admin              bool                  `json:"admin"`
	DefaultViewer      bool                  `json:"default_viewer"`
	Bindings           map[string]authz.Role `json:"bindings"`
	AuthMethod         string                `json:"auth_method"`
	UserID             string                `json:"user_id,omitempty"`
	MustChangePassword bool                  `json:"must_change_password,omitempty"`
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	principal := principalFrom(r.Context())
	bindings := principal.Bindings
	if bindings == nil {
		bindings = map[string]authz.Role{}
	}
	writeJSON(w, http.StatusOK, meResponse{
		Name:               principal.Name,
		Root:               principal.Root,
		Admin:              principal.Admin,
		DefaultViewer:      principal.DefaultViewer,
		Bindings:           bindings,
		AuthMethod:         principal.AuthMethod,
		UserID:             principal.UserID,
		MustChangePassword: principal.MustChangePassword,
	})
}
