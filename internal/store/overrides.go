// Package store provides SQLite-backed persistence for ShipGuard.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Override records that a team may deploy despite an active freeze window.
type Override struct {
	ID           int64     `json:"id"`
	FreezeWindow int64     `json:"freeze_window_id"`
	Team         string    `json:"team"`
	Allowed      bool      `json:"allowed"`
	Reason       string    `json:"reason"`
	CreatedAt    time.Time `json:"created_at"`
}

// CreateOverride inserts an override for a team on a freeze window. The team
// must exist; a missing team returns ErrNotFound.
func CreateOverride(ctx context.Context, db *sql.DB, o Override) (Override, error) {
	if o.Reason == "" {
		return Override{}, fmt.Errorf("override reason must not be empty")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Override{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	var teamID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM teams WHERE name = ?`, o.Team).Scan(&teamID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Override{}, ErrNotFound
		}
		return Override{}, fmt.Errorf("lookup team %q: %w", o.Team, err)
	}
	var fwID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM freeze_windows WHERE id = ?`, o.FreezeWindow).Scan(&fwID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Override{}, ErrNotFound
		}
		return Override{}, fmt.Errorf("lookup freeze window %d: %w", o.FreezeWindow, err)
	}

	allowed := 0
	if o.Allowed {
		allowed = 1
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO overrides (freeze_window_id, team_id, allowed, reason)
VALUES (?, ?, ?, ?) ON CONFLICT (freeze_window_id, team_id) DO UPDATE SET allowed = excluded.allowed, reason = excluded.reason`,
		fwID, teamID, allowed, o.Reason)
	if err != nil {
		return Override{}, fmt.Errorf("insert override: %w", err)
	}
	id64, err := res.LastInsertId()
	if err != nil {
		return Override{}, fmt.Errorf("last insert id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Override{}, fmt.Errorf("commit: %w", err)
	}
	return GetOverride(ctx, db, id64)
}

// GetOverride returns the override with the given id.
func GetOverride(ctx context.Context, db *sql.DB, id int64) (Override, error) {
	var o Override
	var createdAt string
	var allowed int
	if err := db.QueryRowContext(ctx,
		`SELECT o.id, o.freeze_window_id, t.name, o.allowed, o.reason, o.created_at
FROM overrides o JOIN teams t ON t.id = o.team_id WHERE o.id = ?`, id).Scan(
		&o.ID, &o.FreezeWindow, &o.Team, &allowed, &o.Reason, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Override{}, ErrNotFound
		}
		return Override{}, fmt.Errorf("get override %d: %w", id, err)
	}
	o.Allowed = allowed != 0
	if t, err := parseTime(createdAt); err == nil {
		o.CreatedAt = t
	}
	return o, nil
}

// ListOverrides returns overrides for a freeze window.
func ListOverrides(ctx context.Context, db *sql.DB, freezeWindowID int64) ([]Override, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT o.id, o.freeze_window_id, t.name, o.allowed, o.reason, o.created_at
FROM overrides o JOIN teams t ON t.id = o.team_id WHERE o.freeze_window_id = ? ORDER BY t.name`, freezeWindowID)
	if err != nil {
		return nil, fmt.Errorf("query overrides: %w", err)
	}
	defer rows.Close()
	var out []Override
	for rows.Next() {
		var o Override
		var createdAt string
		var allowed int
		if err := rows.Scan(&o.ID, &o.FreezeWindow, &o.Team, &allowed, &o.Reason, &createdAt); err != nil {
			return nil, fmt.Errorf("scan override: %w", err)
		}
		o.Allowed = allowed != 0
		if t, err := parseTime(createdAt); err == nil {
			o.CreatedAt = t
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overrides: %w", err)
	}
	return out, nil
}

// DeleteOverride removes an override by id.
func DeleteOverride(ctx context.Context, db *sql.DB, id int64) error {
	res, err := db.ExecContext(ctx, `DELETE FROM overrides WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete override %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
