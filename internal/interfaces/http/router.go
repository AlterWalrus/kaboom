package http

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"kanban-dashboard/internal/interfaces/http/handlers"
)

// NewRouter builds the HTTP router and wires it to the handlers.
func NewRouter(db *sql.DB) http.Handler {
	health := handlers.NewHealth(db)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", health.Liveness)
	mux.HandleFunc("GET /health/db", health.Readiness)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"not found"}`))
	})

	return logRequests(mux)
}

// logRequests prints one line per request so `docker compose logs` stays readable.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
