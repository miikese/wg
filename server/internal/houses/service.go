package houses

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Service provisions one durable home per authenticated player.
type Service struct {
	db      *pgxpool.Pool
	content Content
}

// NewService binds validated content to persistence.
func NewService(db *pgxpool.Pool, c Content) *Service { return &Service{db: db, content: c} }

// Home is private account state; the client cannot choose its owner or layout.
type Home struct {
	ID       string `json:"id"`
	LayoutID string `json:"layout_id"`
}

// Ensure assigns the content-defined starter to new and existing accounts lazily.
func (s *Service) Ensure(ctx context.Context, player string) (Home, error) {
	var h Home
	if _, err := s.db.Exec(ctx, `INSERT INTO houses(player_id,layout_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, player, s.content.Starter); err != nil {
		return h, err
	}
	if err := s.db.QueryRow(ctx, `SELECT player_id::text,layout_id FROM houses WHERE player_id=$1`, player).Scan(&h.ID, &h.LayoutID); err != nil {
		return h, err
	}
	if _, ok := s.content.Layouts[h.LayoutID]; !ok {
		return h, fmt.Errorf("stored house layout unavailable")
	}
	return h, nil
}
