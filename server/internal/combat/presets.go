package combat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Preset is one of five durable, private practice builds.
type Preset struct {
	ID      int     `json:"preset_id"`
	Name    string  `json:"name"`
	Loadout Loadout `json:"loadout"`
}

// Service binds owner-scoped build storage to the gateway pool and catalog.
type Service struct {
	db     *pgxpool.Pool
	config *Config
}

// NewService binds build storage to the immutable validated range catalog.
func NewService(db *pgxpool.Pool, c *Config) *Service { return &Service{db: db, config: c} }

// Save atomically replaces one private build after compatibility validation.
func (s *Service) Save(ctx context.Context, player string, p Preset) error {
	if p.ID < 1 || p.ID > 5 || len(p.Name) > 40 {
		return errors.New("invalid preset")
	}
	if _, _, err := s.config.Resolve(p.Loadout); err != nil {
		return err
	}
	raw, err := json.Marshal(p.Loadout)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO weapon_loadouts(player_id,preset_id,name,loadout) VALUES($1,$2,$3,$4) ON CONFLICT(player_id,preset_id) DO UPDATE SET name=excluded.name,loadout=excluded.loadout`, player, p.ID, strings.TrimSpace(p.Name), raw)
	return err
}

// List returns only the authenticated owner's numbered builds.
func (s *Service) List(ctx context.Context, player string) ([]Preset, error) {
	rows, err := s.db.Query(ctx, `SELECT preset_id,name,loadout FROM weapon_loadouts WHERE player_id=$1 ORDER BY preset_id`, player)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Preset{}
	for rows.Next() {
		var p Preset
		var raw []byte
		if err = rows.Scan(&p.ID, &p.Name, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &p.Loadout); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// Load revalidates a private build against the current catalog.
func (s *Service) Load(ctx context.Context, player string, id int) (Loadout, error) {
	var l Loadout
	var raw []byte
	if id < 1 || id > 5 {
		return l, errors.New("invalid preset")
	}
	err := s.db.QueryRow(ctx, `SELECT loadout FROM weapon_loadouts WHERE player_id=$1 AND preset_id=$2`, player, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, errors.New("preset not found")
	}
	if err != nil {
		return l, err
	}
	if err = json.Unmarshal(raw, &l); err != nil {
		return l, err
	}
	_, _, err = s.config.Resolve(l)
	return l, err
}
