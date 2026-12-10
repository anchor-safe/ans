package api

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
)

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "audit_list") {
		return
	}
	if s.auditLog == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "audit log is unavailable", nil)
		return
	}
	opts, err := auditOptions(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	start := s.now()
	page, err := s.auditLog.ListAudit(r.Context(), opts)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "audit_read", Decision: "allow", DurationMS: time.Since(start).Milliseconds()}); err != nil {
		s.auditUnavailable(w)
		return
	}
	events := page.Records
	if events == nil {
		events = []audit.Record{}
	}
	var next any
	if page.NextBeforeID != 0 {
		next = encodeAuditCursor(page.NextBeforeID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":      events,
		"next_cursor": next,
		"retention": map[string]any{
			"max_events": s.auditRet.MaxEvents,
			"max_age":    s.auditRet.MaxAge.String(),
		},
	})
}

func auditOptions(r *http.Request) (audit.ListOptions, error) {
	query := r.URL.Query()
	opts := audit.ListOptions{Limit: audit.DefaultListLimit}
	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > audit.MaxListLimit {
			return audit.ListOptions{}, errInvalidQuery("limit must be between 1 and 500")
		}
		opts.Limit = value
	}
	if raw := strings.TrimSpace(query.Get("cursor")); raw != "" {
		id, err := decodeAuditCursor(raw)
		if err != nil {
			return audit.ListOptions{}, errInvalidQuery("cursor is invalid")
		}
		opts.BeforeID = id
	}
	decision := strings.TrimSpace(query.Get("decision"))
	if decision != "" && decision != "allow" && decision != "deny" {
		return audit.ListOptions{}, errInvalidQuery("decision must be allow or deny")
	}
	opts.Decision = decision
	opts.Op = strings.TrimSpace(query.Get("op"))
	opts.Caller = strings.TrimSpace(query.Get("caller"))
	opts.CallerID = strings.TrimSpace(query.Get("caller_id"))
	opts.Project = strings.TrimSpace(query.Get("project"))
	opts.Env = strings.TrimSpace(query.Get("env"))
	opts.Secret = strings.TrimSpace(query.Get("secret"))
	opts.RequestID = strings.TrimSpace(query.Get("request_id"))
	if raw := strings.TrimSpace(query.Get("from")); raw != "" {
		value, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return audit.ListOptions{}, errInvalidQuery("from must be RFC3339")
		}
		opts.From = value
	}
	if raw := strings.TrimSpace(query.Get("to")); raw != "" {
		value, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return audit.ListOptions{}, errInvalidQuery("to must be RFC3339")
		}
		opts.To = value
	}
	if !opts.From.IsZero() && !opts.To.IsZero() && opts.From.After(opts.To) {
		return audit.ListOptions{}, errInvalidQuery("from must not be after to")
	}
	return opts, nil
}

type errInvalidQuery string

func (e errInvalidQuery) Error() string { return string(e) }

func encodeAuditCursor(id uint64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatUint(id, 10)))
}

func decodeAuditCursor(raw string) (uint64, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseUint(string(decoded), 10, 64)
	if err != nil || id == 0 {
		return 0, errInvalidQuery("cursor is invalid")
	}
	return id, nil
}
