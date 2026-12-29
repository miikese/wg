package launcher

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
)

// ContentHandler serves immutable visual metadata, never player or admission state.
type ContentHandler struct {
	data   []byte
	tokens *auth.Tokens
}

// NewContentHandler binds rendering metadata to the actual gateway configuration.
func NewContentHandler(path string, zones world.Content, definitions []missions.Definition, outfits []wardrobe.OutfitSet, tokens *auth.Tokens) (*ContentHandler, error) {
	f, err := os.Open(path) // #nosec G304 -- Operator-configured content path, never a request path.
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	hub, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(hub) > 1<<20 || !json.Valid(hub) || !strings.HasPrefix(strings.TrimSpace(string(hub)), "{") {
		return nil, fmt.Errorf("invalid browser hub JSON content")
	}
	data, err := json.Marshal(struct {
		Version  int                   `json:"version"`
		World    world.Content         `json:"world"`
		Hub      json.RawMessage       `json:"hub"`
		Missions []missions.Definition `json:"missions"`
		Outfits  []wardrobe.OutfitSet  `json:"outfits,omitempty"`
	}{protocol.Version, zones, hub, definitions, outfits})
	if err != nil {
		return nil, err
	}
	return &ContentHandler{data: data, tokens: tokens}, nil
}

// Routes registers the access-token-protected browser content endpoint.
func (h *ContentHandler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/play/content", h.serve)
}

func (h *ContentHandler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fields := strings.Fields(r.Header.Get("Authorization"))
	valid := len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") && r.URL.RawQuery == ""
	if valid {
		_, err := h.tokens.Parse(fields[1], "access")
		valid = err == nil
	}
	if !valid {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": protocol.Error{Code: "unauthorized", Message: "Use an access token in the authorization header."}})
		return
	}
	_, _ = w.Write(h.data)
}
