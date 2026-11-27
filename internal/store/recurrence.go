package store

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Source prefixes identify materialized entries in freeze_windows.
const (
	SourceManual    = "manual"
	SourceRecurring = "recurring:<id>:<ts>"
	SourceHoliday   = "holiday:<date>"
)

// RecurringFreeze is a deploy-freeze rule that repeats every weekday.
type RecurringFreeze struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Team      string    `json:"team,omitempty"`
	Weekday   int       `json:"weekday"` // 0=Sunday .. 6=Saturday
	StartTime string    `json:"start_time"` // "HH:MM"
	EndTime   string    `json:"end_time"`   // "HH:MM"
	Reason    string    `json:"reason"`
	Until     string    `json:"until,omitempty"` // "YYYY-MM-DD", empty = forever
	CreatedAt time.Time `json:"created_at"`
}

// CreateRecurringFreeze inserts a new recurring freeze rule.
func CreateRecurringFreeze(ctx context.Context, db *sql.DB, rf RecurringFreeze) (*RecurringFreeze, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	var teamID sql.NullInt64
	if rf.Team != "" {
		id, err := ensureTeam(ctx, tx, rf.Team)
		if err != nil {
			return nil, fmt.Errorf("ensure team: %w", err)
		}
		teamID.Int64 = id
		teamID.Valid = true
	}

	if _, err := parseClock(rf.StartTime); err != nil {
		return nil, fmt.Errorf("parse start_time: %w", err)
	}
	if _, err := parseClock(rf.EndTime); err != nil {
		return nil, fmt.Errorf("parse end_time: %w", err)
	}
	st, _ := parseClock(rf.StartTime)
	et, _ := parseClock(rf.EndTime)
	if !et.After(st) {
		return nil, fmt.Errorf("end_time must be after start_time")
	}
	if rf.Weekday < 0 || rf.Weekday > 6 {
		return nil, fmt.Errorf("weekday must be 0..6")
	}

	rows, err := tx.ExecContext(ctx,
		`INSERT INTO recurring_freezes (name, team_id, weekday, start_time, end_time, reason, until, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rf.Name, teamID, rf.Weekday, rf.StartTime, rf.EndTime, rf.Reason, rf.Until, rf.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert recurring: %w", err)
	}
	id, _ := rows.LastInsertId()
	created := rf
	created.ID = id
	if created.CreatedAt.IsZero() {
		created.CreatedAt = time.Now().UTC()
	}
	return &created, nil
}

// ListRecurringFreezes returns all recurring freeze rules, optionally joined with team names.
func ListRecurringFreezes(ctx context.Context, db *sql.DB) ([]RecurringFreeze, error) {
	rows, err := db.QueryContext(ctx, `SELECT r.id, r.name, t.name AS team_name, r.weekday, r.start_time, r.end_time, r.reason, r.until, r.created_at FROM recurring_freezes r LEFT JOIN teams t ON t.id = r.team_id ORDER BY r.id`)
	if err != nil {
		return nil, fmt.Errorf("query recurring_freezes: %w", err)
	}
	defer rows.Close()
	var out []RecurringFreeze
	for rows.Next() {
		var rf RecurringFreeze
		var teamName sql.NullString
		var weekday int
		var startTime, endTime, reason, until, createdAt string
		if err := rows.Scan(&rf.ID, &rf.Name, &teamName, &weekday, &startTime, &endTime, &reason, &until, &createdAt); err != nil {
			return nil, fmt.Errorf("scan recurring: %w", err)
		}
		rf.Team = ""
		if teamName.Valid {
			rf.Team = teamName.String
		}
		rf.Weekday = weekday
		rf.StartTime = startTime
		rf.EndTime = endTime
		rf.Reason = reason
		rf.Until = until
		if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
			rf.CreatedAt = t
		}
		out = append(out, rf)
	}
	return out, rows.Err()
}

// DeleteRecurringFreeze removes a recurring freeze rule by ID.
func DeleteRecurringFreeze(ctx context.Context, db *sql.DB, id int64) error {
	res, err := db.ExecContext(ctx, `DELETE FROM recurring_freezes WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete recurring: %w", err)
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

// ExpandRecurringFreezes creates concrete freeze windows for occurrences of each rule
// between from and until (inclusive). Returns how many windows were created.
func ExpandRecurringFreezes(ctx context.Context, db *sql.DB, from, until time.Time) (int, error) {
	rules, err := ListRecurringFreezes(ctx, db)
	if err != nil {
		return 0, err
	}
	startDay := dayOf(from)
	endDay := dayOf(until)
	created := 0
	for _, rf := range rules {
		st, err := parseClock(rf.StartTime)
		if err != nil {
			continue
		}
		et, err := parseClock(rf.EndTime)
		if err != nil || !et.After(st) {
			continue
		}
		d := startDay
		for !d.After(endDay) {
			if d.Weekday() == time.Weekday(rf.Weekday) {
				if rf.Until != "" {
					if u, err := parseDateOnly(rf.Until); err == nil && d.After(u) {
						break
					}
				}
				startsAt := time.Date(d.Year(), d.Month(), d.Day(), st.Hour(), st.Minute(), 0, 0, time.UTC)
							endsAt := time.Date(d.Year(), d.Month(), d.Day(), et.Hour(), et.Minute(), 0, 0, time.UTC)
				src := fmt.Sprintf("recurring:%d:%s", rf.ID, startsAt.Format(time.RFC3339))
				exists, err := sourceExists(ctx, db, src)
				if err != nil {
					return created, err
				}
				if !exists {
					if _, err := CreateFreezeWindow(ctx, db, FreezeWindow{
						Name:     rf.Name,
						Team:     rf.Team,
						StartsAt: startsAt,
						EndsAt:   endsAt,
						Reason:   rf.Reason,
						Source:   src,
					}); err != nil {
						return created, fmt.Errorf("create window %q: %w", rf.Name, err)
					}
					created++
				}
			}
			d = d.AddDate(0, 0, 1)
		}
	}
	return created, nil
}

// sourceExists reports whether a freeze window with the given source already exists.
func sourceExists(ctx context.Context, db *sql.DB, source string) (bool, error) {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM freeze_windows WHERE source = ?`, source).Scan(&n); err != nil {
		return false, fmt.Errorf("count source %q: %w", source, err)
	}
	return n > 0, nil
}

// ImportHolidaysCSV parses CSV rows (date,name[,reason]) and creates holiday entries plus
// one all-day freeze window (00:00:00–23:59:59.999) for each date, avoiding duplicates.
func ImportHolidaysCSV(ctx context.Context, db *sql.DB, r io.Reader) (int, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	if _, err := cr.Read(); err != nil {
		return 0, fmt.Errorf("read csv header: %w", err)
	}
	created := 0
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return created, fmt.Errorf("read csv row: %w", err)
		}
		if len(rec) < 2 {
			continue
		}
		dateStr := strings.TrimSpace(rec[0])
		name := strings.TrimSpace(rec[1])
		reason := ""
		if len(rec) > 2 {
			reason = strings.TrimSpace(rec[2])
		}
		date, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			return created, fmt.Errorf("parse holiday date %q: %w", dateStr, err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO holidays (name, date, reason) VALUES (?, ?, ?) ON CONFLICT (date) DO UPDATE SET name = excluded.name, reason = excluded.reason`,
			name, dateStr, reason); err != nil {
			return created, fmt.Errorf("upsert holiday %q: %w", name, err)
		}
		src := "holiday:" + dateStr
		exists, err := sourceExists(ctx, db, src)
		if err != nil {
			return created, err
		}
		if exists {
			continue
		}
		starts := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
		ends := starts.Add(24*time.Hour - time.Millisecond)
		if _, err := CreateFreezeWindow(ctx, db, FreezeWindow{
			Name:     name,
			StartsAt: starts,
			EndsAt:   ends,
			Reason:   reason,
			Source:   src,
		}); err != nil {
			return created, fmt.Errorf("create holiday freeze window %q: %w", name, err)
		}
		created++
	}
	return created, nil
}

// dayOf truncates t to its calendar date in UTC at midnight.
func dayOf(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// parseClock parses "HH:MM" into a UTC time-of-day anchored at 2000-01-01.
func parseClock(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) != 5 || s[2] != ':' {
		return time.Time{}, fmt.Errorf("invalid clock %q (want HH:MM)", s)
	}
	h, err := strconv.Atoi(s[:2])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid clock %q: %w", s, err)
	}
	m, err := strconv.Atoi(s[3:])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid clock %q: %w", s, err)
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return time.Time{}, fmt.Errorf("invalid clock %q", s)
	}
	return time.Date(2000, 1, 1, h, m, 0, 0, time.UTC), nil
}

// parseDateOnly parses "YYYY-MM-DD" into a UTC date at midnight.
func parseDateOnly(s string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(s))
}
