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

	r.Route("/api/v1", func(r chi.Router) {
		// Milestones M2+ mount their handlers here.
		r.Get("/schema", func(w http.ResponseWriter, r *http.Request) {
			v, err := store.SchemaVersion(r.Context(), deps.DB)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]int{"schema_version": v})
		})
	})

	return r
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
