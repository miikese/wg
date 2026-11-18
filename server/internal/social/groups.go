package social

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (s *Service) groupCommand(ctx context.Context, tx pgx.Tx, a string, c Command) error {
	family := strings.HasPrefix(c.Action, "family_") || strings.HasPrefix(c.Action, "vault_")
	table, members, invites, id := "parties", "party_members", "party_invites", "party_id"
	if family {
		table, members, invites, id = "families", "family_members", "family_invites", "family_id"
	}
	g, err := s.readGroup(ctx, tx, a, family)
	if err != nil {
		return err
	}
	switch c.Action {
	case "party_create", "family_create":
		if g != nil {
			return ErrConflict
		}
		var groupID string
		if family {
			err = tx.QueryRow(ctx, `INSERT INTO families(name,boss,base_key) VALUES($1,$2,$3) RETURNING id::text`, c.Name, a, s.policy.FamilyBase).Scan(&groupID)
			if err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO family_members(player_id,family_id,rank) VALUES($1,$2,'boss')`, a, groupID)
			}
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO parties(leader) VALUES($1) RETURNING id::text`, a).Scan(&groupID)
			if err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO party_members(player_id,party_id) VALUES($1,$2)`, a, groupID)
			}
		}
		return err
	case "party_accept", "family_accept", "party_decline", "family_decline":
		if strings.HasSuffix(c.Action, "_decline") {
			_, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s=$1 AND target_id=$2`, invites, id), c.GroupID, a)
			return err
		}
		if g != nil {
			return ErrConflict
		}
		var inviter string
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT inviter::text FROM %s WHERE %s=$1 AND target_id=$2 AND expires_at>now()`, invites, id), c.GroupID, a).Scan(&inviter); err != nil {
			return err
		}
		issuer, err := s.readGroup(ctx, tx, inviter, family)
		if err != nil {
			return err
		}
		if issuer == nil || issuer.ID != c.GroupID || !canInvite(issuer, inviter, family) {
			return ErrDenied
		}
		limit := s.policy.PartyMaxMembers
		if family {
			limit = s.policy.FamilyMaxMembers
		}
		if len(issuer.Members) >= limit {
			return ErrFull
		}
		for _, m := range issuer.Members {
			yes, e := blocked(ctx, tx, a, m.PlayerID)
			if e != nil {
				return e
			}
			if yes {
				return ErrDenied
			}
		}
		if family {
			_, err = tx.Exec(ctx, `INSERT INTO family_members(player_id,family_id,rank) VALUES($1,$2,'member')`, a, c.GroupID)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO party_members(player_id,party_id) VALUES($1,$2)`, a, c.GroupID)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE target_id=$1`, invites), a)
		return err
	}
	if g == nil {
		return ErrNotFound
	}
	switch c.Action {
	case "party_invite", "family_invite":
		if !canInvite(g, a, family) {
			return ErrDenied
		}
		for _, m := range g.Members {
			if m.PlayerID == c.TargetID {
				return ErrConflict
			}
		}
		yes, e := blocked(ctx, tx, a, c.TargetID)
		if e != nil {
			return e
		}
		if yes {
			return ErrDenied
		}
		other, e := s.readGroup(ctx, tx, c.TargetID, family)
		if e != nil {
			return e
		}
		if other != nil {
			return ErrConflict
		}
		limit := s.policy.PartyMaxMembers
		if family {
			limit = s.policy.FamilyMaxMembers
		}
		if len(g.Members) >= limit {
			return ErrFull
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE expires_at<=now()`, invites)); err != nil {
			return err
		}
		var pending int
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s=$1`, invites, id), g.ID).Scan(&pending); err != nil {
			return err
		}
		if pending >= limit {
			return ErrFull
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s(%s,target_id,inviter,expires_at) VALUES($1,$2,$3,now()+$4::double precision*interval '1 second') ON CONFLICT(%s,target_id) DO UPDATE SET inviter=$3,expires_at=EXCLUDED.expires_at`, invites, id, id), g.ID, c.TargetID, a, s.policy.InviteTTLSeconds)
		return err
	case "party_kick", "family_kick":
		if !canKick(g, a, c.TargetID, family) {
			return ErrDenied
		}
		r, e := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s=$1 AND player_id=$2`, members, id), g.ID, c.TargetID)
		if e == nil && r.RowsAffected() != 1 {
			return ErrNotFound
		}
		return e
	case "party_leave", "family_leave":
		if family && g.Leader == a {
			return ErrDenied
		}
		if !family && g.Leader == a {
			if len(g.Members) == 1 {
				_, err = tx.Exec(ctx, `DELETE FROM parties WHERE id=$1`, g.ID)
				return err
			}
			for _, m := range g.Members {
				if m.PlayerID != a {
					_, err = tx.Exec(ctx, `UPDATE parties SET leader=$2 WHERE id=$1`, g.ID, m.PlayerID)
					break
				}
			}
			if err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s=$1 AND player_id=$2`, members, id), g.ID, a); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE inviter=$1`, invites), a)
		return err
	case "family_rank":
		if g.Leader != a {
			return ErrDenied
		}
		r, e := tx.Exec(ctx, `UPDATE family_members SET rank=$3 WHERE family_id=$1 AND player_id=$2 AND rank<>'boss'`, g.ID, c.TargetID, c.Rank)
		if e == nil && r.RowsAffected() != 1 {
			return ErrNotFound
		}
		return e
	case "family_transfer":
		if g.Leader != a {
			return ErrDenied
		}
		found := false
		for _, m := range g.Members {
			if m.PlayerID == c.TargetID {
				found = true
			}
		}
		if !found {
			return ErrNotFound
		}
		if _, err = tx.Exec(ctx, `UPDATE family_members SET rank='captain' WHERE family_id=$1 AND player_id=$2`, g.ID, a); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE family_members SET rank='boss' WHERE family_id=$1 AND player_id=$2`, g.ID, c.TargetID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE families SET boss=$2 WHERE id=$1`, g.ID, c.TargetID)
		return err
	case "family_disband":
		if g.Leader != a {
			return ErrDenied
		}
		if g.VaultCoins != 0 {
			return ErrFunds
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id=$1`, table), g.ID)
		return err
	case "vault_deposit", "vault_withdraw":
		return s.vault(ctx, tx, a, g, c)
	}
	return ErrInvalid
}

func memberRank(g *Group, a string) string {
	for _, m := range g.Members {
		if m.PlayerID == a {
			return m.Rank
		}
	}
	return ""
}
func canInvite(g *Group, a string, family bool) bool {
	if !family {
		return g.Leader == a
	}
	r := memberRank(g, a)
	return r == "boss" || r == "captain"
}
func canKick(g *Group, a, b string, family bool) bool {
	if g.Leader == b {
		return false
	}
	if !family {
		return g.Leader == a
	}
	return memberRank(g, a) == "boss" || memberRank(g, a) == "captain" && memberRank(g, b) == "member"
}

func (s *Service) vault(ctx context.Context, tx pgx.Tx, a string, g *Group, c Command) error {
	if c.Amount > s.policy.MaxVaultTransfer {
		return ErrInvalid
	}
	signed := c.Amount
	if c.Action == "vault_withdraw" {
		signed = -signed
	}
	var prior int64
	var priorFamily string
	err := tx.QueryRow(ctx, `SELECT amount,family_id::text FROM family_vault_ledger WHERE player_id=$1 AND request_id=$2`, a, c.RequestID).Scan(&prior, &priorFamily)
	if err == nil {
		if prior != signed || priorFamily != g.ID {
			return ErrConflict
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if signed < 0 && !canInvite(g, a, true) {
		return ErrDenied
	}
	// Match mission/wardrobe lock order to serialize coin spending with rewards.
	if _, err = tx.Exec(ctx, `SELECT id FROM players WHERE id=$1 FOR UPDATE`, a); err != nil {
		return err
	}
	var coins int64
	if err = tx.QueryRow(ctx, `SELECT coins FROM characters WHERE player_id=$1 FOR UPDATE`, a).Scan(&coins); err != nil {
		return err
	}
	const maxBalance int64 = 9000000000000000
	if signed > 0 && (coins < signed || g.VaultCoins > maxBalance-signed) || signed < 0 && (g.VaultCoins < -signed || coins > maxBalance+signed) {
		return ErrFunds
	}
	if _, err = tx.Exec(ctx, `UPDATE characters SET coins=coins-$2 WHERE player_id=$1`, a, signed); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE families SET vault_coins=vault_coins+$2 WHERE id=$1`, g.ID, signed); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO family_vault_ledger(family_id,player_id,amount,request_id) VALUES($1,$2,$3,$4)`, g.ID, a, signed, c.RequestID)
	return err
}
