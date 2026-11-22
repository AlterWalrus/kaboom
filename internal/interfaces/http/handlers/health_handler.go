package handlers

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"
)

// Health exposes liveness and readiness probes.
type Health struct {
	db *sql.DB
}

// NewHealth builds the health handler around the database pool.
func NewHealth(db *sql.DB) *Health {
	return &Health{db: db}
}

// Liveness answers as long as the process is running.
func (h *Health) Liveness(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "kaboom-api",
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

// Readiness also checks that MySQL is reachable.
func (h *Health) Readiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		// Log the driver detail server-side; the response stays generic so the
		// probe never leaks connection internals to a caller.
		log.Printf("health/db: %v", err)
		respondJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":   "degraded",
			"database": "down",
		})
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"database": "up",
	})
}
