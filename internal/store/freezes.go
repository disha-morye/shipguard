// Package store provides SQLite-backed persistence for ShipGuard.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// ErrAlreadyEnded is returned when ending a freeze window that has already ended.
var ErrAlreadyEnded = errors.New("freeze window already ended")

// FreezeWindow is one deploy-freeze period. An empty Team means the freeze
// applies to every team (global freeze). Source distinguishes manual entries
// ("manual") from materialized recurring instances ("recurring:<id>:<ts>") and
// holiday imports ("holiday:<YYYY-MM-DD>").
type FreezeWindow struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Team      string    `json:"team,omitempty"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
	Source    string    `json:"source,omitempty"`
}

// ActiveAt reports whether the window covers t.
func (w FreezeWindow) ActiveAt(t time.Time) bool {
	return !t.Before(w.StartsAt) && t.Before(w.EndsAt)
}

// freezeScan reads one freeze window row, joining the team name when present.
func freezeScan(ctx context.Context, q func(dest ...any) error) (FreezeWindow, error) {
	var w FreezeWindow
	var team sql.NullString
	var startsAt, endsAt, createdAt, src string
	if err := q(&w.ID, &w.Name, &team, &startsAt, &endsAt, &w.Reason, &createdAt, &src); err != nil {
		return FreezeWindow{}, fmt.Errorf("scan freeze window: %w", err)
	}
	if team.Valid {
		w.Team = team.String
	}
	w.Source = src
	var err error
	if w.StartsAt, err = parseTime(startsAt); err != nil {
		return FreezeWindow{}, fmt.Errorf("parse starts_at: %w", err)
	}
	if w.EndsAt, err = parseTime(endsAt); err != nil {
		return FreezeWindow{}, fmt.Errorf("parse ends_at: %w", err)
	}
	if w.CreatedAt, err = parseTime(createdAt); err != nil {
		return FreezeWindow{}, fmt.Errorf("parse created_at: %w", err)
	}
	return w, nil
}

// GetFreezeWindow returns the freeze window with the given id.
func GetFreezeWindow(ctx context.Context, db *sql.DB, id int64) (FreezeWindow, error) {
	q := `SELECT fw.id, fw.name, t.name, fw.starts_at, fw.ends_at, fw.reason, fw.created_at, fw.source
FROM freeze_windows fw LEFT JOIN teams t ON t.id = fw.team_id WHERE fw.id = ?`
	w, err := freezeScan(ctx, func(dest ...any) error {
		return db.QueryRowContext(ctx, q, id).Scan(dest...)
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FreezeWindow{}, ErrNotFound
		}
		return FreezeWindow{}, fmt.Errorf("get freeze window %d: %w", id, err)
	}
	return w, nil
}

// CreateFreezeWindow inserts a new freeze window. Team is optional; a non-empty
// team name is created on the fly. StartsAt/EndsAt are normalized to UTC and
// ends_at must be after starts_at.
func CreateFreezeWindow(ctx context.Context, db *sql.DB, w FreezeWindow) (FreezeWindow, error) {
	if w.Name == "" {
		return FreezeWindow{}, fmt.Errorf("freeze window name must not be empty")
	}
	w.StartsAt = w.StartsAt.UTC()
	w.EndsAt = w.EndsAt.UTC()
	if !w.EndsAt.After(w.StartsAt) {
		return FreezeWindow{}, fmt.Errorf("ends_at must be after starts_at")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return FreezeWindow{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	var teamID sql.NullInt64
	if w.Team != "" {
		id, err := ensureTeam(ctx, tx, w.Team)
		if err != nil {
			return FreezeWindow{}, err
		}
		teamID.Int64 = id
		teamID.Valid = true
	}

	source := w.Source
	if source == "" {
		source = "manual"
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO freeze_windows (name, team_id, starts_at, ends_at, reason, source)
VALUES (?, ?, ?, ?, ?, ?)`,
		w.Name, teamID, formatTime(w.StartsAt), formatTime(w.EndsAt), w.Reason, source)
	if err != nil {
		return FreezeWindow{}, fmt.Errorf("insert freeze window: %w", err)
	}
	id64, err := res.LastInsertId()
	if err != nil {
		return FreezeWindow{}, fmt.Errorf("last insert id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return FreezeWindow{}, fmt.Errorf("commit: %w", err)
	}
	return GetFreezeWindow(ctx, db, id64)
}

// ensureTeam inserts the team if missing and returns its id.
func ensureTeam(ctx context.Context, ex execer, name string) (int64, error) {
	var id int64
	if _, err := ex.ExecContext(ctx, `INSERT INTO teams (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
		return 0, fmt.Errorf("ensure team insert: %w", err)
	}
	if err := ex.QueryRowContext(ctx, `SELECT id FROM teams WHERE name = ?`, name).Scan(&id); err != nil {
		return 0, fmt.Errorf("ensure team lookup: %w", err)
	}
	return id, nil
}

// ListFreezeWindows returns freeze windows, optionally filtered by team. When
// includeEnded is false only windows whose starts_at is <= now are returned.
// If team != "", windows are filtered to match that team name exactly; global
// windows (team null) are excluded. If team is empty, all teams and global
// windows are considered.
func ListFreezeWindows(ctx context.Context, db *sql.DB, team string, now time.Time, includeEnded bool) ([]FreezeWindow, error) {
	conds := []string{}
	args := []any{}
	if !includeEnded {
		conds = append(conds, "fw.starts_at <= ?")
		args = append(args, formatTime(now))
	}
	if team != "" {
		conds = append(conds, "t.name = ?")
		args = append(args, team)
	} else {
		// team empty: include all teams and global windows
		conds = append(conds, "1=1")
	}
	query := `SELECT fw.id, fw.name, t.name, fw.starts_at, fw.ends_at, fw.reason, fw.created_at, fw.source
FROM freeze_windows fw LEFT JOIN teams t ON t.id = fw.team_id`
	if len(conds) > 0 {
		query += " WHERE " + joinConds(conds)
	}
	query += " ORDER BY fw.starts_at, fw.name"

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query freeze windows: %w", err)
	}
	defer rows.Close()
	var out []FreezeWindow
	for rows.Next() {
		w, err := freezeScan(ctx, func(dest ...any) error {
			return rows.Scan(dest...)
		})
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate freeze windows: %w", err)
	}
	return out, nil
}

func joinConds(conds []string) string {
	out := ""
	for i, c := range conds {
		if i > 0 {
			out += " AND "
		}
		out += c
	}
	return out
}

// EndFreezeWindow closes window id early. Windows not yet started are deleted
// (cancelled); running windows have ends_at set to now. A window that has
// already ended returns ErrAlreadyEnded.
func EndFreezeWindow(ctx context.Context, db *sql.DB, id int64, now time.Time) error {
	now = now.UTC()
	var startsAt, endsAt string
	if err := db.QueryRowContext(ctx,
		`SELECT starts_at, ends_at FROM freeze_windows WHERE id = ?`, id).Scan(&startsAt, &endsAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("read freeze window %d: %w", id, err)
	}
	st, err := parseTime(startsAt)
	if err != nil {
		return fmt.Errorf("parse starts_at: %w", err)
	}
	en, err := parseTime(endsAt)
	if err != nil {
		return fmt.Errorf("parse ends_at: %w", err)
	}

	if now.Before(st) {
		if _, err := db.ExecContext(ctx, `DELETE FROM freeze_windows WHERE id = ?`, id); err != nil {
			return fmt.Errorf("delete freeze window %d: %w", id, err)
		}
		return nil
	}
	if !now.Before(en) {
		return ErrAlreadyEnded
	}
	if _, err := db.ExecContext(ctx, `UPDATE freeze_windows SET ends_at = ? WHERE id = ?`,
		formatTime(now), id); err != nil {
		return fmt.Errorf("end freeze window %d: %w", id, err)
	}
	return nil
}

// formatTime renders t as the RFC3339-with-milliseconds form stored in SQLite.
func formatTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// parseTime parses an RFC3339 (optionally with fractional seconds) timestamp.
func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}

// execer is any statement executor (db or tx).
type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
