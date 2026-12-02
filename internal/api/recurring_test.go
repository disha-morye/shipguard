package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/disha-morye/shipguard/internal/store"
)

func TestRecurringFreezesRoutes(t *testing.T) {
	r := newTestRouterWithDB(t)

	// Create a weekly recurring freeze.
	body := map[string]any{
		"name":       "weekly-freeze",
		"team":       "team-gamma",
		"weekday":    4, // Thursday
		"start_time": "02:00",
		"end_time":   "03:00",
		"reason":     "release freeze",
	}
	buf, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/recurring-freezes", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("create recurring freeze: status = %d, body: %s", rec.Code, rec.Body.String())
	}
	var rf store.RecurringFreeze
	if err := json.Unmarshal(rec.Body.Bytes(), &rf); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if rf.ID == 0 {
		t.Fatal("created recurring freeze should have an id")
	}

	// List should include it.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/recurring-freezes", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list recurring freezes: status = %d, body: %s", rec.Code, rec.Body.String())
	}
	var list []store.RecurringFreeze
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(list) != 1 || list[0].ID != rf.ID {
		t.Fatalf("expected list of 1 containing id %d, got %v", rf.ID, list)
	}

	// Expand should materialize occurrences for the given window.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/recurring-freezes/expand?from=2026-11-12T00:00:00Z&until=2026-11-19T00:00:00Z", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expand recurring freezes: status = %d, body: %s", rec.Code, rec.Body.String())
	}
	var out map[string]int
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal expand: %v", err)
	}
	if out["created"] < 1 {
		t.Errorf("expected at least one expanded freeze, got %v", out)
	}
}
