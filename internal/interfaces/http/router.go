package http

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"kanban-dashboard/internal/interfaces/http/handlers"
)

// Dependencies are the handlers the router exposes. The composition root
// (cmd/api) builds them, so this package never reaches into the infrastructure.
type Dependencies struct {
	DB     *sql.DB
	Boards *handlers.Boards
}

// NewRouter builds the HTTP router and wires it to the handlers.
func NewRouter(deps Dependencies) http.Handler {
	health := handlers.NewHealth(deps.DB)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", health.Liveness)
	mux.HandleFunc("GET /health/db", health.Readiness)
	mux.HandleFunc("GET /boards", deps.Boards.List)

	return logRequests(jsonErrors(mux))
}

// jsonErrors answers unmatched routes and wrong methods with the same error
// envelope as the handlers. The standard mux only produces plain text, so the
// request is replayed against a writer that records the status without sending
// anything, and the real response is written afterwards.
func jsonErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler, pattern := mux.Handler(r)
		if pattern != "" {
			handler.ServeHTTP(w, r)
			return
		}

		probe := &statusProbe{header: make(http.Header)}
		handler.ServeHTTP(probe, r)

		if allow := probe.header.Get("Allow"); allow != "" {
			w.Header().Set("Allow", allow)
		}
		if probe.status == http.StatusMethodNotAllowed {
			handlers.RespondError(w, http.StatusMethodNotAllowed, handlers.CodeMethodNotAllowed, nil)
			return
		}

		handlers.RespondError(w, http.StatusNotFound, handlers.CodeNotFound, nil)
	})
}

// statusProbe records what a handler would write without touching the network.
type statusProbe struct {
	status int
	header http.Header
}

func (p *statusProbe) Header() http.Header         { return p.header }
func (p *statusProbe) Write(b []byte) (int, error) { return len(b), nil }
func (p *statusProbe) WriteHeader(status int)      { p.status = status }

// logRequests prints one line per request so `docker compose logs` stays readable.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
