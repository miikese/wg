package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/project-mission/project-mission/server/internal/strictjson"
)

// Handler exposes the versioned account REST API.
type Handler struct {
	service *Service
	limiter *Limiter
	logger  *slog.Logger
}

// NewHandler composes HTTP transport with the account service and limiter.
func NewHandler(service *Service, limiter *Limiter, logger *slog.Logger) *Handler {
	return &Handler{service: service, limiter: limiter, logger: logger}
}

// Routes registers Phase 1 endpoints on the gateway mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/auth/register", h.rateLimit(http.HandlerFunc(h.register)))
	mux.Handle("POST /api/v1/auth/login", h.rateLimit(http.HandlerFunc(h.login)))
	mux.Handle("POST /api/v1/auth/refresh", h.rateLimit(http.HandlerFunc(h.refresh)))
	mux.Handle("POST /api/v1/auth/logout", h.rateLimit(http.HandlerFunc(h.logout)))
	mux.HandleFunc("POST /api/v1/characters", h.createCharacter)
	mux.HandleFunc("GET /api/v1/characters", h.characters)
	mux.HandleFunc("GET /api/v1/skills", h.skillsCatalog)
	mux.HandleFunc("GET /api/v1/characters/{character}/skills", h.characterSkills)
	mux.HandleFunc("POST /api/v1/characters/{character}/skills/rankup", h.rankUp)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func (h *Handler) failure(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		writeError(w, 400, "invalid_input", "Invalid request fields.")
	case errors.Is(err, ErrUnauthorized):
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, 401, "unauthorized", "Invalid credentials or token.")
	case errors.Is(err, ErrConflict):
		writeError(w, 409, "conflict", "Account or character already exists.")
	case errors.Is(err, ErrNotFound):
		writeError(w, 404, "not_found", "Character was not found.")
	default:
		h.logger.ErrorContext(r.Context(), "account request failed", "path", r.URL.Path, "error", err)
		w.Header().Set("Retry-After", "1")
		writeError(w, 503, "service_unavailable", "Account service temporarily unavailable.")
	}
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, 415, "unsupported_media_type", "Use application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	data, err := io.ReadAll(r.Body)
	if err == nil {
		err = strictjson.Validate(data)
	}
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, 413, "body_too_large", "Request body exceeds 8192 bytes.")
		} else {
			writeError(w, 400, "invalid_input", "Invalid JSON request.")
		}
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(value); err == nil {
		err = decoder.Decode(new(any))
		if errors.Is(err, io.EOF) {
			return true
		}
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, 413, "body_too_large", "Request body exceeds 8192 bytes.")
	} else {
		writeError(w, 400, "invalid_input", "Invalid JSON request.")
	}
	return false
}

func (h *Handler) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			writeError(w, 400, "invalid_input", "Invalid connection address.")
			return
		}
		if parsed := net.ParseIP(ip); parsed != nil {
			ip = parsed.String()
		} else {
			writeError(w, 400, "invalid_input", "Invalid connection address.")
			return
		}
		allowed, ttl, err := h.limiter.Allow(r.Context(), ip)
		if err != nil {
			h.failure(w, r, err)
			return
		}
		if !allowed {
			seconds := int64((ttl + time.Second - 1) / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
			writeError(w, 429, "rate_limited", "Too many authentication requests.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !decode(w, r, &input) {
		return
	}
	player, err := h.service.Register(r.Context(), input.Email, input.Password)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	writeJSON(w, 201, player)
}
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !decode(w, r, &input) {
		return
	}
	pair, err := h.service.Login(r.Context(), input.Email, input.Password)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	writeJSON(w, 200, pair)
}
func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var input refreshRequest
	if !decode(w, r, &input) {
		return
	}
	pair, err := h.service.Refresh(r.Context(), input.RefreshToken)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	writeJSON(w, 200, pair)
}
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var input refreshRequest
	if !decode(w, r, &input) {
		return
	}
	if err := h.service.Logout(r.Context(), input.RefreshToken); err != nil {
		h.failure(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(204)
}
func (h *Handler) identity(w http.ResponseWriter, r *http.Request) (string, bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		h.failure(w, r, ErrUnauthorized)
		return "", false
	}
	claims, err := h.service.tokens.Parse(parts[1], "access")
	if err != nil {
		h.failure(w, r, err)
		return "", false
	}
	return claims.Subject, true
}
func (h *Handler) createCharacter(w http.ResponseWriter, r *http.Request) {
	player, ok := h.identity(w, r)
	if !ok {
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &input) {
		return
	}
	character, err := h.service.CreateCharacter(r.Context(), player, input.Name)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	writeJSON(w, 201, character)
}
func (h *Handler) characters(w http.ResponseWriter, r *http.Request) {
	player, ok := h.identity(w, r)
	if !ok {
		return
	}
	characters, err := h.service.Characters(r.Context(), player)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"characters": characters})
}
func (h *Handler) skillsCatalog(w http.ResponseWriter, _ *http.Request) {
	if h.service.SkillTree() == nil {
		writeError(w, 503, "service_unavailable", "Skills catalog is not configured.")
		return
	}
	writeJSON(w, 200, h.service.SkillTree())
}
func (h *Handler) characterSkills(w http.ResponseWriter, r *http.Request) {
	player, ok := h.identity(w, r)
	if !ok {
		return
	}
	view, err := h.service.CharacterSkills(r.Context(), player, r.PathValue("character"))
	if err != nil {
		h.failure(w, r, err)
		return
	}
	writeJSON(w, 200, view)
}
func (h *Handler) rankUp(w http.ResponseWriter, r *http.Request) {
	player, ok := h.identity(w, r)
	if !ok {
		return
	}
	var input struct {
		Skill string `json:"skill"`
	}
	if !decode(w, r, &input) || input.Skill == "" {
		if input.Skill == "" {
			writeError(w, 400, "invalid_input", "skill is required.")
		}
		return
	}
	view, err := h.service.RankUp(r.Context(), player, r.PathValue("character"), input.Skill)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	writeJSON(w, 200, view)
}
