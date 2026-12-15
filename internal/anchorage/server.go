package anchorage

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxPassphraseBody = 8 << 10
	maxKeysetBody     = 1 << 20
	castOffDelay      = 750 * time.Millisecond
)

// Server is the Anchorage HTTP surface. Only the token holder can read the
// keyset; health and readiness stay open.
type Server struct {
	service *Service
	token   string
	logger  *slog.Logger
	castMu  sync.Mutex
}

// NewServer validates the token and builds the handler set.
func NewServer(service *Service, token string, logger *slog.Logger) (*Server, error) {
	if service == nil {
		return nil, errors.New("anchorage: service is required")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("anchorage: token is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{service: service, token: token, logger: logger}, nil
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /v1/anchorage/status", s.authed(s.status))
	mux.HandleFunc("GET /v1/anchorage/backups", s.authed(s.backups))
	mux.HandleFunc("POST /v1/anchorage/cast-off", s.authed(s.castOff))
	mux.HandleFunc("POST /v1/anchorage/moor", s.authed(s.moor))
	mux.HandleFunc("GET /v1/anchorage/keyset", s.authed(s.keyset))
	mux.HandleFunc("PUT /v1/anchorage/keyset", s.authed(s.replaceKeyset))
	mux.HandleFunc("GET /v1/anchorage/lifeboat", s.authed(s.lifeboat))
	mux.HandleFunc("POST /v1/anchorage/import", s.authed(s.importKeyset))
	mux.HandleFunc("POST /v1/anchorage/tow", s.authed(s.tow))
	return s.headers(mux)
}

func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !equalToken(bearer(r), s.token) {
			s.event(r, "auth", "deny")
			writeError(w, http.StatusUnauthorized, "unauthenticated", "a valid bearer token is required")
			return
		}
		next(w, r)
	}
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, _ *http.Request) {
	status := s.service.Status()
	if status.State != Underway {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not_ready",
			"reason": "anchorage_moored",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "state": string(status.State)})
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.service.Status())
}

func (s *Server) backups(w http.ResponseWriter, r *http.Request) {
	objects, err := s.service.ListBackups(r.Context())
	switch {
	case errors.Is(err, ErrBackupNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "backup_disabled", "anchorage envelope backup is not configured")
		return
	case err != nil:
		s.fail(w, r, "backups", err)
		return
	}
	if objects == nil {
		objects = []BackupObject{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": objects})
}

func (s *Server) castOff(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Passphrase string `json:"passphrase"`
		Init       bool   `json:"init"`
	}
	if err := readJSON(w, r, maxPassphraseBody, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_argument", err.Error())
		return
	}
	// Serialize attempts so parallel callers cannot multiply the Argon2 cost.
	s.castMu.Lock()
	var status Status
	var err error
	if req.Init {
		status, err = s.service.CastOffInit(r.Context(), req.Passphrase)
	} else {
		status, err = s.service.CastOff(r.Context(), req.Passphrase)
	}
	switch {
	case err == nil:
		s.castMu.Unlock()
	case errors.Is(err, ErrPassphrase):
		s.castMu.Unlock()
		time.Sleep(castOffDelay)
		s.event(r, "cast_off", "deny")
		writeError(w, http.StatusBadRequest, "invalid_passphrase", "the passphrase did not open the keyset")
		return
	case errors.Is(err, ErrNotInitialized):
		s.castMu.Unlock()
		writeError(w, http.StatusConflict, "anchorage_not_initialized", "initialize the anchorage before casting off")
		return
	default:
		s.castMu.Unlock()
		s.fail(w, r, "cast_off", err)
		return
	}
	s.event(r, "cast_off", "allow")
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) moor(w http.ResponseWriter, r *http.Request) {
	status := s.service.Moor()
	s.event(r, "moor", "allow")
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) keyset(w http.ResponseWriter, r *http.Request) {
	keyset, version, err := s.service.Keyset()
	if errors.Is(err, ErrMoored) {
		s.event(r, "keyset", "deny")
		writeError(w, http.StatusConflict, "anchorage_moored", "the anchorage is moored")
		return
	}
	if err != nil {
		s.fail(w, r, "keyset", err)
		return
	}
	defer wipe(keyset)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Ans-Anchorage-Version", strconv.FormatUint(version, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(keyset)
	s.event(r, "keyset", "allow")
}

func (s *Server) replaceKeyset(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxKeysetBody))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "invalid_argument", "keyset body is too large")
		return
	}
	status, err := s.service.ReplaceKeyset(r.Context(), raw)
	switch {
	case err == nil:
	case errors.Is(err, ErrMoored):
		s.event(r, "keyset_replace", "deny")
		writeError(w, http.StatusConflict, "anchorage_moored", "the anchorage is moored")
		return
	case errors.Is(err, ErrInvalidKeyset):
		writeError(w, http.StatusBadRequest, "invalid_keyset", "the body is not an AEAD Tink keyset")
		return
	default:
		s.fail(w, r, "keyset_replace", err)
		return
	}
	s.event(r, "keyset_replace", "allow")
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) lifeboat(w http.ResponseWriter, r *http.Request) {
	recipient := strings.TrimSpace(r.URL.Query().Get("recipient"))
	if recipient == "" {
		writeError(w, http.StatusBadRequest, "invalid_argument", "recipient is required")
		return
	}
	ciphertext, err := s.service.Lifeboat(recipient)
	switch {
	case errors.Is(err, ErrMoored):
		s.event(r, "lifeboat", "deny")
		writeError(w, http.StatusConflict, "anchorage_moored", "the anchorage is moored")
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid_argument", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(ciphertext)
	s.event(r, "lifeboat", "allow")
}

func (s *Server) importKeyset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Passphrase string `json:"passphrase"`
		Keyset     []byte `json:"keyset"`
	}
	if err := readJSON(w, r, maxKeysetBody, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_argument", err.Error())
		return
	}
	status, err := s.service.Import(r.Context(), req.Passphrase, req.Keyset)
	if errors.Is(err, ErrInvalidKeyset) {
		writeError(w, http.StatusBadRequest, "invalid_keyset", "the body does not contain an AEAD Tink keyset")
		return
	}
	if err != nil {
		s.fail(w, r, "import", err)
		return
	}
	s.event(r, "import", "allow")
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) tow(w http.ResponseWriter, r *http.Request) {
	keyset, kek, params, salt, version, err := s.service.Export()
	if errors.Is(err, ErrMoored) {
		writeError(w, http.StatusConflict, "anchorage_moored", "the anchorage is moored")
		return
	}
	if err != nil {
		s.fail(w, r, "tow", err)
		return
	}
	defer wipe(keyset)
	defer wipe(kek)
	s.event(r, "tow", "allow")
	writeJSON(w, http.StatusOK, towResponse{Version: version, Keyset: keyset, KEK: kek, Params: params, Salt: salt})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	s.logger.Error("anchorage request failed", "op", op, "remote", remote(r), "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "the anchorage request failed")
}

func (s *Server) event(r *http.Request, op, decision string) {
	s.logger.Info("anchorage event", "op", op, "decision", decision, "remote", remote(r))
}

func remote(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	if len(value) < 7 || !strings.EqualFold(value[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(value[7:])
}

func readJSON(w http.ResponseWriter, r *http.Request, limit int64, target any) error {
	body := http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(body)
	if err := decoder.Decode(target); err != nil {
		return errors.New("the request body is not valid JSON")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, code int, errorCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": errorCode, "message": message},
	})
}
