package combat_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestSavedBuildDurabilityOwnershipAndValidation(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var owner, other string
	for i, dest := range []*string{&owner, &other} {
		if err = db.QueryRow(ctx, `INSERT INTO players(email,password_hash) VALUES($1,'test-hash') RETURNING id::text`, []string{"build-owner@test.example", "build-other@test.example"}[i]).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	c := &combat.Config{Weapons: []combat.Weapon{{ID: "ar4", Class: "rifle", Range: 100, Recoil: 1}}, Attachments: []combat.Attachment{{ID: "scope4", Slot: "optic", Classes: []string{"rifle"}, Magnification: 4, RecoilMultiplier: 1, RangeMultiplier: 1}}}
	s := combat.NewService(db, c)
	p := combat.Preset{ID: 1, Name: "Scope build", Loadout: combat.Loadout{Weapon: "ar4", Optic: "scope4"}}
	if err = s.Save(ctx, owner, p); err != nil {
		t.Fatal(err)
	}
	s = combat.NewService(db, c)
	got, err := s.Load(ctx, owner, 1)
	if err != nil || got != p.Loadout {
		t.Fatal("new service lost build", got, err)
	}
	if _, err = s.Load(ctx, other, 1); err == nil {
		t.Fatal("other player loaded private build")
	}
	bad := p
	bad.ID = 6
	if err = s.Save(ctx, owner, bad); err == nil {
		t.Fatal("sixth preset accepted")
	}
	bad = p
	bad.Loadout.Optic = "fake"
	if err = s.Save(ctx, owner, bad); err == nil {
		t.Fatal("unlicensed catalog key accepted")
	}
	list, err := s.List(ctx, owner)
	if err != nil || len(list) != 1 || list[0].Loadout != p.Loadout {
		t.Fatal(list, err)
	}
}
