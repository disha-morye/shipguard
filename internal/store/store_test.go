package store

import (
	"context"
	"database/sql"
	"testing"
)

func TestOpenAndMigrate(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// Verify all tables exist
	tables := []string{"teams", "freeze_windows", "overrides", "audit", "schema_migrations"}
	for _, tbl := range tables {
		var name string
		err := db.QueryRowContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name=?", tbl).Scan(&name)
		if err != nil {
			t.Errorf("table %s not found: %v", tbl, err)
		}
	}
}

func TestSchemaVersion(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	v, err := SchemaVersion(ctx, db)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if v != 1 {
		t.Errorf("SchemaVersion = %d, want 1", v)
	}
}

func TestInsertTeam(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	result, err := db.ExecContext(ctx, "INSERT INTO teams (name) VALUES (?)", "team-alpha")
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}
	if id != 1 {
		t.Errorf("id = %d, want 1", id)
	}
}

func TestInsertFreezeWindow(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// Insert team first
	_, err = db.ExecContext(ctx, "INSERT INTO teams (name) VALUES (?)", "team-beta")
	if err != nil {
		t.Fatalf("Insert team: %v", err)
	}

	result, err := db.ExecContext(ctx, `
INSERT INTO freeze_windows (name, team_id, starts_at, ends_at, reason)
VALUES (?, ?, ?, ?, ?)`,
		"test-freeze", 1, "2024-01-01T00:00:00Z", "2024-01-02T00:00:00Z", "maintenance")
	if err != nil {
		t.Fatalf("Insert freeze window: %v", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}
	if id != 1 {
		t.Errorf("id = %d, want 1", id)
	}
}

func TestInsertAudit(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	result, err := db.ExecContext(ctx, `
INSERT INTO audit (action, team, allowed, reason, actor, detail)
VALUES (?, ?, ?, ?, ?, ?)`,
		"check", "team-alpha", 1, "allowed", "test", "detail")
	if err != nil {
		t.Fatalf("Insert audit: %v", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}
	if id != 1 {
		t.Errorf("id = %d, want 1", id)
	}
}

func TestInsertOverride(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// Insert team and freeze window first
	_, err = db.ExecContext(ctx, "INSERT INTO teams (name) VALUES (?)", "team-gamma")
	if err != nil {
		t.Fatalf("Insert team: %v", err)
	}

	_, err = db.ExecContext(ctx, `
INSERT INTO freeze_windows (name, team_id, starts_at, ends_at, reason)
VALUES (?, ?, ?, ?, ?)`,
		"test-freeze", 1, "2024-01-01T00:00:00Z", "2024-01-02T00:00:00Z", "maintenance")
	if err != nil {
		t.Fatalf("Insert freeze window: %v", err)
	}

	result, err := db.ExecContext(ctx, `
INSERT INTO overrides (freeze_window_id, team_id, allowed, reason)
VALUES (?, ?, ?, ?)`,
		1, 1, 1, "critical fix")
	if err != nil {
		t.Fatalf("Insert override: %v", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}
	if id != 1 {
		t.Errorf("id = %d, want 1", id)
	}
}

func TestSchemaVersionEmpty(t *testing.T) {
	// Test with a nil db (should error)
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// No schema applied, so SchemaVersion should return 0
	v, err := SchemaVersion(ctx, db)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if v != 0 {
		t.Errorf("SchemaVersion = %d, want 0", v)
	}
}
