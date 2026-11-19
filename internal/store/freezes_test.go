package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func mustParse(t *testing.T, s string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("UTC")
	if err != nil {
		t.Fatalf("time.LoadLocation(UTC): %v", err)
	}
	tm, err := time.ParseInLocation(time.RFC3339, s, loc)
	if err != nil {
		t.Fatalf("time.Parse(%q): %v", s, err)
	}
	return tm
}

func TestCreateGlobalFreezeWindow(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	defer db.Close()

	w, err := CreateFreezeWindow(ctx, db, FreezeWindow{
		Name:     "maintenance",
		StartsAt: mustParse(t, "2024-01-01T00:00:00Z"),
		EndsAt:   mustParse(t, "2024-01-02T00:00:00Z"),
		Reason:   "scheduled maintenance",
	})
	if err != nil {
		t.Fatalf("CreateFreezeWindow: %v", err)
	}
	if w.ID != 1 {
		t.Errorf("id = %d, want 1", w.ID)
	}
	if w.Team != "" {
		t.Errorf("team = %q, want \"\" (global)", w.Team)
	}
	if w.Reason != "scheduled maintenance" {
		t.Errorf("reason = %q", w.Reason)
	}
	if !w.StartsAt.Equal(mustParse(t, "2024-01-01T00:00:00Z")) {
		t.Errorf("starts_at = %v", w.StartsAt)
	}
	if !w.EndsAt.Equal(mustParse(t, "2024-01-02T00:00:00Z")) {
		t.Errorf("ends_at = %v", w.EndsAt)
	}

	got, err := GetFreezeWindow(ctx, db, 1)
	if err != nil {
		t.Fatalf("GetFreezeWindow: %v", err)
	}
	if got.Name != "maintenance" || got.Team != "" {
		t.Errorf("got = %+v", got)
	}
}

func TestCreateTeamFreezeWindowCreatesTeam(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	defer db.Close()

	w, err := CreateFreezeWindow(ctx, db, FreezeWindow{
		Name:     "team-alpha freeze",
		Team:     "team-alpha",
		StartsAt: mustParse(t, "2024-01-03T00:00:00Z"),
		EndsAt:   mustParse(t, "2024-01-04T00:00:00Z"),
	})
	if err != nil {
		t.Fatalf("CreateFreezeWindow: %v", err)
	}
	if w.Team != "team-alpha" {
		t.Errorf("team = %q, want team-alpha", w.Team)
	}

	// Same team name reused elsewhere should not duplicate rows.
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM teams WHERE name = ?`, "team-alpha").Scan(&count); err != nil {
		t.Fatalf("count teams: %v", err)
	}
	if count != 1 {
		t.Errorf("team count = %d, want 1", count)
	}
}

func TestCreateFreezeWindowValidates(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	defer db.Close()

	cases := []struct {
		name string
		w    FreezeWindow
	}{
		{"empty name", FreezeWindow{StartsAt: mustParse(t, "2024-01-01T00:00:00Z"), EndsAt: mustParse(t, "2024-01-02T00:00:00Z")}},
		{"ends before starts", FreezeWindow{Name: "bad", StartsAt: mustParse(t, "2024-01-02T00:00:00Z"), EndsAt: mustParse(t, "2024-01-01T00:00:00Z")}},
		{"ends equal starts", FreezeWindow{Name: "bad", StartsAt: mustParse(t, "2024-01-02T00:00:00Z"), EndsAt: mustParse(t, "2024-01-02T00:00:00Z")}},
	}
	for _, tc := range cases {
		if _, err := CreateFreezeWindow(ctx, db, tc.w); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestListFreezeWindows(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	defer db.Close()

	mustCreate := func(name, team string, start, end string) int64 {
		w, err := CreateFreezeWindow(ctx, db, FreezeWindow{
			Name:     name,
			Team:     team,
			StartsAt: mustParse(t, start),
			EndsAt:   mustParse(t, end),
		})
		if err != nil {
			t.Fatalf("CreateFreezeWindow: %v", err)
		}
		return w.ID
	}
	g := mustCreate("global", "", "2024-01-01T00:00:00Z", "2024-01-10T00:00:00Z")
	a := mustCreate("team-a early", "team-a", "2024-01-01T00:00:00Z", "2024-01-02T00:00:00Z")
	b := mustCreate("team-b future", "team-b", "2024-01-20T00:00:00Z", "2024-01-21T00:00:00Z")

	now := mustParse(t, "2024-01-05T00:00:00Z")

	all, err := ListFreezeWindows(ctx, db, "", now, false)
	if err != nil {
		t.Fatalf("ListFreezeWindows: %v", err)
	}
	ids := map[int64]bool{}
	for _, w := range all {
		ids[w.ID] = true
	}
	if !ids[g] || !ids[a] || ids[b] {
		t.Errorf("expected global + active team-a window only, got ids %v", ids)
	}

	teamView, err := ListFreezeWindows(ctx, db, "team-a", now, false)
	if err != nil {
		t.Fatalf("ListFreezeWindows: %v", err)
	}
	if len(teamView) != 1 || teamView[0].Name != "team-a early" || teamView[0].Team != "team-a" {
		t.Errorf("unexpected team-a view: %+v", teamView)
	}

	// include ended: everything including future windows.
	allEnded, err := ListFreezeWindows(ctx, db, "", now, true)
	if err != nil {
		t.Fatalf("ListFreezeWindows: %v", err)
	}
	if len(allEnded) != 3 {
		t.Errorf("expected 3 windows, got %d", len(allEnded))
	}
}

func TestEndFreezeWindow(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	defer db.Close()

	// Active window ends early.
	id, err := CreateFreezeWindow(ctx, db, FreezeWindow{
		Name:     "running freeze",
		StartsAt: mustParse(t, "2024-01-01T00:00:00Z"),
		EndsAt:   mustParse(t, "2024-01-10T00:00:00Z"),
	})
	if err != nil {
		t.Fatalf("CreateFreezeWindow: %v", err)
	}
	now := mustParse(t, "2024-01-05T00:00:00Z")
	if err := EndFreezeWindow(ctx, db, id.ID, now); err != nil {
		t.Fatalf("EndFreezeWindow: %v", err)
	}
	got, err := GetFreezeWindow(ctx, db, id.ID)
	if err != nil {
		t.Fatalf("GetFreezeWindow: %v", err)
	}
	if !got.EndsAt.Equal(now) {
		t.Errorf("ends_at = %v, want %v", got.EndsAt, now)
	}

	// Future window is cancelled (deleted).
	futureID, err := CreateFreezeWindow(ctx, db, FreezeWindow{
		Name:     "future freeze",
		StartsAt: mustParse(t, "2024-02-01T00:00:00Z"),
		EndsAt:   mustParse(t, "2024-02-10T00:00:00Z"),
	})
	if err != nil {
		t.Fatalf("CreateFreezeWindow: %v", err)
	}
	if err := EndFreezeWindow(ctx, db, futureID.ID, now); err != nil {
		t.Fatalf("EndFreezeWindow: %v", err)
	}
	if _, err := GetFreezeWindow(ctx, db, futureID.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for cancelled window, got %v", err)
	}

	// Already ended window errors.
	pastID, err := CreateFreezeWindow(ctx, db, FreezeWindow{
		Name:     "past freeze",
		StartsAt: mustParse(t, "2023-12-01T00:00:00Z"),
		EndsAt:   mustParse(t, "2023-12-02T00:00:00Z"),
	})
	if err != nil {
		t.Fatalf("CreateFreezeWindow: %v", err)
	}
	if err := EndFreezeWindow(ctx, db, pastID.ID, now); !errors.Is(err, ErrAlreadyEnded) {
		t.Errorf("expected ErrAlreadyEnded, got %v", err)
	}

	// Unknown window errors.
	if err := EndFreezeWindow(ctx, db, 99999, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func openTemp(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	db, err := sql.Open("sqlite", t.TempDir()+"/test.db?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return db
}

var _ = errors.Is
