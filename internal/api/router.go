// Package api wires the HTTP surface of ShipGuard.
package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/disha-morye/shipguard/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Dependencies supplies the runtime needs for api handlers.
type Dependencies struct {
	DB *sql.DB
}

// NewRouter builds the chi router for the ShipGuard service.
// db must already be migrated (see store.Open).
func NewRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// CI hook: gate deployments for a team.
	r.Get("/check", handleCheck(deps))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/schema", func(w http.ResponseWriter, r *http.Request) {
			v, err := store.SchemaVersion(r.Context(), deps.DB)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]int{"schema_version": v})
		})

		r.Route("/freeze-windows", func(r chi.Router) {
			r.Post("/", handleCreateFreezeWindow(deps))
			r.Get("/", handleListFreezeWindows(deps))
			r.Get("/{id}", handleGetFreezeWindow(deps))
			r.Post("/{id}/end", handleEndFreezeWindow(deps))
		})

		r.Route("/overrides", func(r chi.Router) {
			r.Post("/", handleCreateOverride(deps))
			r.Get("/", handleListOverrides(deps))
			r.Delete("/{id}", handleDeleteOverride(deps))
		})

		r.Route("/api/v1/recurring-freezes", func(r chi.Router) {
			r.Post("/", handleCreateRecurringFreeze(deps))
			r.Get("/", handleListRecurringFreezes(deps))
			r.Delete("/{id}", handleDeleteRecurringFreeze(deps))
			r.Post("/expand", handleExpandRecurringFreezes(deps))
		})

		r.Post("/api/v1/holidays/import", handleImportHolidaysCSV(deps))
	})

	return r
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
