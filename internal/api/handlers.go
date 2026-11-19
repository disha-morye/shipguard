// Package api provides HTTP handlers for ShipGuard.
package api

import (
	"encoding/json"
	"errors"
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

// handleCreateFreezeWindow handles POST /api/v1/freeze-windows.
func handleCreateFreezeWindow(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var req createFreezeWindowRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
			return
		}
		startsAt, err := time.Parse(time.RFC3339, req.StartsAt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid starts_at (RFC3339 required)"})
			return
		}
		endsAt, err := time.Parse(time.RFC3339, req.EndsAt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid ends_at (RFC3339 required)"})
			return
		}
		if req.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name must not be empty"})
			return
		}
		created, err := store.CreateFreezeWindow(ctx, deps.DB, store.FreezeWindow{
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