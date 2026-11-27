// Package api provides HTTP handlers for ShipGuard.
package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/disha-morye/shipguard/internal/store"
	"github.com/go-chi/chi/v5"
)

// createFreezeWindowRequest is the JSON body for POST /api/v1/freeze-windows.
type createFreezeWindowRequest struct {
	Name     string `json:"name"`
	Team     string `json:"team,omitempty"`
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
	Reason   string `json:"reason"`
}

// createOverrideRequest is the JSON body for POST /api/v1/overrides.
type createOverrideRequest struct {
	FreezeWindowID int64  `json:"freeze_window_id"`
	Team           string `json:"team"`
	Allowed        bool   `json:"allowed"`
	Reason         string `json:"reason"`
}

// freezeWindowResponse wraps a freeze window for JSON responses.
type freezeWindowResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Team      string    `json:"team,omitempty"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// overrideResponse wraps an override for JSON responses.
type overrideResponse struct {
	ID           int64  `json:"id"`
	FreezeWindow int64  `json:"freeze_window_id"`
	Team         string `json:"team"`
	Allowed      bool   `json:"allowed"`
	Reason       string `json:"reason"`
	CreatedAt    time.Time `json:"created_at"`
}

func toFreezeWindowResponse(w store.FreezeWindow) freezeWindowResponse {
	return freezeWindowResponse{
		ID:        w.ID,
		Name:      w.Name,
		Team:      w.Team,
		StartsAt:  w.StartsAt,
		EndsAt:    w.EndsAt,
		Reason:    w.Reason,
		CreatedAt: w.CreatedAt,
	}
}

func toOverrideResponse(o store.Override) overrideResponse {
	return overrideResponse{
		ID:           o.ID,
		FreezeWindow: o.FreezeWindow,
		Team:         o.Team,
		Allowed:      o.Allowed,
		Reason:       o.Reason,
		CreatedAt:    o.CreatedAt,
	}
}

// toRecurringResponse wraps a recurring freeze for JSON responses.
func toRecurringResponse(rf *store.RecurringFreeze) map[string]interface{} {
	return map[string]interface{}{
		"id":        rf.ID,
		"name":      rf.Name,
		"team":      rf.Team,
		"weekday":   rf.Weekday,
		"start_time": rf.StartTime,
		"end_time":   rf.EndTime,
		"reason":    rf.Reason,
		"until":     rf.Until,
		"created_at": rf.CreatedAt,
	}
}

// handleCreateFreezeWindow handles POST /api/v1/freeze-windows.
func handleCreateFreezeWindow(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createFreezeWindowRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
			return
		}
		if req.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name must not be empty"})
			return
		}
		startsAt, err := time.Parse(time.RFC3339, req.StartsAt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid starts_at"})
			return
		}
		endsAt, err := time.Parse(time.RFC3339, req.EndsAt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid ends_at"})
			return
		}
		created, err := store.CreateFreezeWindow(r.Context(), deps.DB, store.FreezeWindow{
			Name:     req.Name,
			Team:     req.Team,
			StartsAt: startsAt,
			EndsAt:   endsAt,
			Reason:   req.Reason,
		})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, toFreezeWindowResponse(created))
	}
}

// handleListFreezeWindows handles GET /api/v1/freeze-windows.
func handleListFreezeWindows(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		team := r.URL.Query().Get("team")
		includeEnded := r.URL.Query().Get("include_ended") == "true"
		now := time.Now()
		windows, err := store.ListFreezeWindows(ctx, deps.DB, team, now, includeEnded)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		out := make([]freezeWindowResponse, 0, len(windows))
		for _, w := range windows {
			out = append(out, toFreezeWindowResponse(w))
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// handleGetFreezeWindow handles GET /api/v1/freeze-windows/{id}.
func handleGetFreezeWindow(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseID(chi.URLParam(r, "id"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		w2, err := store.GetFreezeWindow(r.Context(), deps.DB, id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "freeze window not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, toFreezeWindowResponse(w2))
	}
}

// handleEndFreezeWindow handles POST /api/v1/freeze-windows/{id}/end.
func handleEndFreezeWindow(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseID(chi.URLParam(r, "id"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		err = store.EndFreezeWindow(r.Context(), deps.DB, id, time.Now())
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "freeze window not found"})
				return
			}
			if errors.Is(err, store.ErrAlreadyEnded) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "freeze window already ended"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ended"})
	}
}

// handleCreateOverride handles POST /api/v1/overrides.
func handleCreateOverride(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createOverrideRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
			return
		}
		if req.Reason == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason must not be empty"})
			return
		}
		if req.Team == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "team must not be empty"})
			return
		}
		created, err := store.CreateOverride(r.Context(), deps.DB, store.Override{
			FreezeWindow: req.FreezeWindowID,
			Team:         req.Team,
			Allowed:      req.Allowed,
			Reason:       req.Reason,
		})
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "team or freeze window not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, toOverrideResponse(created))
	}
}

// handleListOverrides handles GET /api/v1/overrides?freeze_window_id=N.
func handleListOverrides(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fwID, err := parseID(r.URL.Query().Get("freeze_window_id"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "freeze_window_id is required"})
			return
		}
		overrides, err := store.ListOverrides(r.Context(), deps.DB, fwID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		out := make([]overrideResponse, 0, len(overrides))
		for _, o := range overrides {
			out = append(out, toOverrideResponse(o))
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// handleDeleteOverride handles DELETE /api/v1/overrides/{id}.
func handleDeleteOverride(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseID(chi.URLParam(r, "id"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := store.DeleteOverride(r.Context(), deps.DB, id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "override not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}

func parseID(s string) (int64, error) {
	if s == "" {
		return 0, errors.New("id is required")
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

// checkResponse is the JSON body returned by GET /check?team=<name>.
type checkResponse struct {
	Allowed bool   `json:"allowed"`
	Team    string `json:"team"`
	Reason  string `json:"reason"`
	Window  *checkWindow `json:"window,omitempty"`
}

// checkWindow is a minimal freeze-window summary embedded in check responses.
type checkWindow struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Reason   string `json:"reason"`
}

// handleCheck handles GET /check?team=<name>.
//
// CI hook: returns 200 when the team has no active freeze window, or an
// override allows deployment during one; returns 403 with the freeze-window
// reason when the team is frozen and has no allowing override. Every call is
// audited.
func handleCheck(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		team := r.URL.Query().Get("team")
		now := time.Now()

		var status int
		var resp checkResponse

		var frozen bool
		var freezeReason string
		var activeFWID int64

		ts := now.UTC().Format("2006-01-02T15:04:05.000Z")

		if team != "" {
			// Check team-scoped freeze window for this team.
			var fwID int64
			var fwName string
			var fwReason string
			err := deps.DB.QueryRowContext(ctx,
				`SELECT f.id, f.name, f.reason
				 FROM freeze_windows f
				 JOIN teams t ON t.id = f.team_id
				 WHERE t.name = ? AND f.starts_at <= ? AND ? <= f.ends_at`,
				team, ts, ts,
			).Scan(&fwID, &fwName, &fwReason)
			if err == nil {
				frozen = true
				activeFWID = fwID
				freezeReason = fwReason
			} else if !errors.Is(err, sql.ErrNoRows) {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}

			// Also check any global freeze window (team_id IS NULL), which
			// applies to every team.
			if !frozen {
				var gReason string
				err := deps.DB.QueryRowContext(ctx,
					`SELECT reason FROM freeze_windows WHERE team_id IS NULL AND starts_at <= ? AND ? <= ends_at`,
					ts, ts,
				).Scan(&gReason)
				if err == nil {
					frozen = true
					activeFWID = 0
					freezeReason = gReason
				} else if !errors.Is(err, sql.ErrNoRows) {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
					return
				}
			}
		} else {
			var gReason string
			err := deps.DB.QueryRowContext(ctx,
				`SELECT reason FROM freeze_windows WHERE team_id IS NULL AND starts_at <= ? AND ? <= ends_at`,
				ts, ts,
			).Scan(&gReason)
			if err == nil {
				frozen = true
				freezeReason = gReason
			} else if !errors.Is(err, sql.ErrNoRows) {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}

		allowed := true
		if frozen {
			// Check whether the team has an override allowing deployment during
			// this freeze window.
			var overrideAllowed int
			err := deps.DB.QueryRowContext(ctx,
				`SELECT o.allowed FROM overrides o
				 JOIN freeze_windows f ON f.id = o.freeze_window_id
				 JOIN teams t ON t.id = o.team_id
				 WHERE t.name = ? AND f.id = ? LIMIT 1`,
				team, activeFWID,
			).Scan(&overrideAllowed)
			if err != nil {
				allowed = false
			} else {
				allowed = overrideAllowed == 1
			}
		}

		if allowed {
			status = http.StatusOK
			resp = checkResponse{Allowed: true, Team: team, Reason: "", Window: nil}
		} else if frozen {
			status = http.StatusForbidden
			resp = checkResponse{Allowed: false, Team: team, Reason: freezeReason, Window: &checkWindow{ID: activeFWID, Name: fmt.Sprintf("freeze-%d", activeFWID), Reason: freezeReason}}
		} else {
			status = http.StatusOK
			resp = checkResponse{Allowed: true, Team: team, Reason: ""}
		}

		// Audit the call.
		_, err := deps.DB.ExecContext(ctx,
			`INSERT INTO audit (ts, action, team, allowed, reason, actor, detail)
			 VALUES (?, 'check', ?, ?, ?, ?, ?)`,
			ts, team, boolInt(resp.Allowed), resp.Reason, r.RemoteAddr, "",
		)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, status, resp)
	}
}

// boolInt converts a bool to the integer used by SQLite columns.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// createRecurringFreeze handles POST /api/v1/recurring-freezes
func handleCreateRecurringFreeze(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req store.RecurringFreeze
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
			return
		}
		created, err := store.CreateRecurringFreeze(r.Context(), deps.DB, req)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, toRecurringResponse(created))
	}
}

// listRecurringFreezes handles GET /api/v1/recurring-freezes
func handleListRecurringFreezes(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		recs, err := store.ListRecurringFreezes(r.Context(), deps.DB)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, recs)
	}
}

// deleteRecurringFreeze handles DELETE /api/v1/recurring-freezes/{id}
func handleDeleteRecurringFreeze(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
			return
		}
		if err := store.DeleteRecurringFreeze(r.Context(), deps.DB, id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "recurring freeze not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	}
}

// expandRecurringFreezes handles POST /api/v1/recurring-freezes/expand?from=&until=
func handleExpandRecurringFreezes(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fromStr := q.Get("from")
		untilStr := q.Get("until")
		if fromStr == "" || untilStr == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from and until query params required"})
			return
		}
		from, err := time.Parse(time.RFC3339, fromStr)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid from param"})
			return
		}
		until, err := time.Parse(time.RFC3339, untilStr)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid until param"})
			return
		}
		created, err := store.ExpandRecurringFreezes(r.Context(), deps.DB, from, until)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"created": created})
	}
}

// importHolidaysCSV handles POST /api/v1/holidays/import (CSV body)
func handleImportHolidaysCSV(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		// Read CSV body
		csvBody, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read body"})
			return
		}
		created, err := store.ImportHolidaysCSV(r.Context(), deps.DB, bytes.NewReader(csvBody))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"imported": created})
	}
}
