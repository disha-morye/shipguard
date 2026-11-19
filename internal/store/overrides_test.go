package store

import (
	"context"
	"testing"
)

func TestCreateOverrideAndList(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	defer db.Close()

	if _, err := CreateFreezeWindow(ctx, db, FreezeWindow{
		Name:     "team freeze",
		Team:     "team-alpha",
		StartsAt: mustParse(t, "2024-01-01T00:00:00Z"),
		EndsAt:   mustParse(t, "2024-01-10T00:00:00Z"),
	}); err != nil {
		t.Fatalf("CreateFreezeWindow: %v", err)
	}

	if _, err := CreateFreezeWindow(ctx, db, FreezeWindow{
		Name:     "team freeze alpha",
		Team:     "team-beta",
		StartsAt: mustParse(t, "2024-01-01T00:00:00Z"),
		EndsAt:   mustParse(t, "2024-01-10T00:00:00Z"),
	}); err != nil {
		t.Fatalf("CreateFreezeWindow: %v", err)
	}

	created, err := CreateOverride(ctx, db, Override{
		FreezeWindow: 1,
		Team:         "team-alpha",
		Allowed:      true,
		Reason:       "hotfix",
	})
	if err != nil {
		t.Fatalf("CreateOverride: %v", err)
	}
	if !created.Allowed {
		t.Errorf("expected Allowed=true, got %v", created.Allowed)
	}

	list, err := ListOverrides(ctx, db, 1)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 override, got %d", len(list))
	}

	if err := DeleteOverride(ctx, db, created.ID); err != nil {
		t.Fatalf("DeleteOverride: %v", err)
	}
}
