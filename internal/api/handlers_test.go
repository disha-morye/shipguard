package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/disha-morye/shipguard/internal/store"
)

func newTestRouterWithDB(t *testing.T) http.Handler {
	t.Helper()
	db, err := store.Open(context.Background(), t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return NewRouter(Dependencies{DB: db})
}

func doJSON(t *testing.T, method, rawURL string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, rawURL, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	newTestRouterWithDB(t).ServeHTTP(rec, req)
	return rec
}

func TestCreateFreezeWindow(t *testing.T) {
	r := newTestRouterWithDB(t)
	body := map[string]any{
		"name":      "release-freeze",
		"starts_at": "2026-11-20T00:00:00Z",
		"ends_at":   "2026-11-21T00:00:00Z",
		"reason":    "quarterly release",
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201; body: %s", rec.Code, rec.Body.String())
	}
	var fw store.FreezeWindow
	if err := json.Unmarshal(rec.Body.Bytes(), &fw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if fw.Name != "release-freeze" {
		t.Errorf("name = %q, want %q", fw.Name, "release-freeze")
	}
	if fw.ID == 0 {
		t.Error("id should not be zero")
	}
}

func TestCreateFreezeWindowMissingName(t *testing.T) {
	r := newTestRouterWithDB(t)
	body := map[string]any{
		"starts_at": "2026-11-20T00:00:00Z",
		"ends_at":   "2026-11-21T00:00:00Z",
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateFreezeWindowInvalidTime(t *testing.T) {
	r := newTestRouterWithDB(t)
	body := map[string]any{
		"name":      "bad",
		"starts_at": "not-a-time",
		"ends_at":   "2026-11-21T00:00:00Z",
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestGetFreezeWindowNotFound(t *testing.T) {
	r := newTestRouterWithDB(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/freeze-windows/999", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestEndFreezeWindowNotFound(t *testing.T) {
	r := newTestRouterWithDB(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows/999/end", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestListFreezeWindowsEmpty(t *testing.T) {
	rec := doJSON(t, http.MethodGet, "/api/v1/freeze-windows", nil)
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	var out []freezeWindowResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out) != 0 {
		t.Errorf("expected empty list, got %d items", len(out))
	}
}

func TestCreateOverride(t *testing.T) {
	r := newTestRouterWithDB(t)
	// Seed the team via freeze window creation (CreateFreezeWindow calls ensureTeam)
	body := map[string]any{
		"name":      "frz-1",
		"team":      "team-alpha",
		"starts_at": "2026-11-20T00:00:00Z",
		"ends_at":   "2026-11-21T00:00:00Z",
		"reason":    "release",
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create freeze window: %d; body: %s", rec.Code, rec.Body.String())
	}
	var fw store.FreezeWindow
	_ = json.Unmarshal(rec.Body.Bytes(), &fw)

	// Create override
	obody := map[string]any{
		"freeze_window_id": fw.ID,
		"team":             "team-alpha",
		"allowed":          true,
		"reason":           "hotfix needed",
	}
	obuf, _ := json.Marshal(obody)
	oreq := httptest.NewRequest(http.MethodPost, "/api/v1/overrides", bytes.NewReader(obuf))
	oreq.Header.Set("Content-Type", "application/json")
	orec := httptest.NewRecorder()
	r.ServeHTTP(orec, oreq)
	if orec.Code != http.StatusCreated {
		t.Errorf("create override: status = %d, want 201; body: %s", orec.Code, orec.Body.String())
	}
}

func TestListOverrides(t *testing.T) {
	r := newTestRouterWithDB(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/overrides?freeze_window_id=1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestDeleteOverrideNotFound(t *testing.T) {
	r := newTestRouterWithDB(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/overrides/999", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestCreateOverrideMissingReason(t *testing.T) {
	r := newTestRouterWithDB(t)
	body := map[string]any{
		"freeze_window_id": 1,
		"team":             "team-alpha",
		"allowed":          true,
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/overrides", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestListFreezeWindowsEmptyStringQuery(t *testing.T) {
	rec := doJSON(t, http.MethodGet, "/api/v1/freeze-windows?team=", nil)
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "[") {
		t.Errorf("body %q does not look like a JSON array", body)
	}
}

func TestCheckNoActiveFreeze(t *testing.T) {
	r := newTestRouterWithDB(t)
	req := httptest.NewRequest(http.MethodGet, "/check?team=team-alpha", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	var resp checkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !resp.Allowed {
		t.Errorf("allowed = false, want true")
	}
	if resp.Team != "team-alpha" {
		t.Errorf("team = %q, want %q", resp.Team, "team-alpha")
	}
}

func TestCheckActiveFreezeReturns403(t *testing.T) {
	r := newTestRouterWithDB(t)
	// Create a freeze window active now.
	now := time.Now()
	startsAt := now.Add(-time.Hour).Format(time.RFC3339)
	endsAt := now.Add(time.Hour).Format(time.RFC3339)
	body := map[string]any{
		"name":      "prod-freeze",
		"starts_at": startsAt,
		"ends_at":   endsAt,
		"reason":    "production freeze",
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create freeze window: %d; body: %s", rec.Code, rec.Body.String())
	}

	// Check endpoint should return 403 for team in that freeze window.
	req = httptest.NewRequest(http.MethodGet, "/check?team=team-alpha", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403; body: %s", rec.Code, rec.Body.String())
	}
	var resp checkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Allowed {
		t.Errorf("allowed = true, want false")
	}
	if resp.Reason != "production freeze" {
		t.Errorf("reason = %q, want %q", resp.Reason, "production freeze")
	}
}

func TestCheckGlobalFreeze(t *testing.T) {
	r := newTestRouterWithDB(t)
	now := time.Now()
	startsAt := now.Add(-time.Hour).Format(time.RFC3339)
	endsAt := now.Add(time.Hour).Format(time.RFC3339)
	body := map[string]any{
		"name":      "global-freeze",
		"starts_at": startsAt,
		"ends_at":   endsAt,
		"reason":    "company-wide freeze",
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create global freeze: %d; body: %s", rec.Code, rec.Body.String())
	}

	// Check endpoint without team param should hit global freeze.
	req = httptest.NewRequest(http.MethodGet, "/check", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403; body: %s", rec.Code, rec.Body.String())
	}
	var resp checkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Allowed {
		t.Errorf("allowed = true, want false")
	}
	if resp.Reason != "company-wide freeze" {
		t.Errorf("reason = %q, want %q", resp.Reason, "company-wide freeze")
	}
}

func TestCheckOverrideAllowsDeploy(t *testing.T) {
	r := newTestRouterWithDB(t)
	now := time.Now()
	startsAt := now.Add(-time.Hour).Format(time.RFC3339)
	endsAt := now.Add(time.Hour).Format(time.RFC3339)
	body := map[string]any{
		"name":      "team-freeze",
		"team":      "team-beta",
		"starts_at": startsAt,
		"ends_at":   endsAt,
		"reason":    "team freeze",
	}
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/freeze-windows", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create team freeze: %d; body: %s", rec.Code, rec.Body.String())
	}
	var fw store.FreezeWindow
	_ = json.Unmarshal(rec.Body.Bytes(), &fw)

	// Create override allowing team-beta to deploy.
	obody := map[string]any{
		"freeze_window_id": fw.ID,
		"team":             "team-beta",
		"allowed":          true,
		"reason":           "hotfix approved",
	}
	obuf, _ := json.Marshal(obody)
	oreq := httptest.NewRequest(http.MethodPost, "/api/v1/overrides", bytes.NewReader(obuf))
	oreq.Header.Set("Content-Type", "application/json")
	orec := httptest.NewRecorder()
	r.ServeHTTP(orec, oreq)
	if orec.Code != http.StatusCreated {
		t.Fatalf("create override: %d; body: %s", orec.Code, orec.Body.String())
	}

	// Check should now allow deployment.
	req = httptest.NewRequest(http.MethodGet, "/check?team=team-beta", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	var resp checkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !resp.Allowed {
		t.Errorf("allowed = false, want true (override should allow)")
	}
}