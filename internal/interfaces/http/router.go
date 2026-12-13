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
	DB         *sql.DB
	Boards     *handlers.Boards
	Stages     *handlers.Stages
	Tasks      *handlers.Tasks
	History    *handlers.History
	Metrics    *handlers.Metrics
	Priorities *handlers.Priorities
	Users      *handlers.Users
	Auth       *handlers.Auth
	Labels     *handlers.Labels
	Hub        *Hub
	// Tokens validates the bearer token of every protected route.
	Tokens TokenValidator
	// Origin is the single browser origin allowed by CORS.
	Origin string
}

// NewRouter builds the HTTP router and wires it to the handlers.
func NewRouter(deps Dependencies) http.Handler {
	health := handlers.NewHealth(deps.DB)

	mux := http.NewServeMux()

	// Public routes: probes and the two endpoints that hand out a token.
	mux.HandleFunc("GET /health", health.Liveness)
	mux.HandleFunc("GET /health/db", health.Readiness)
	mux.HandleFunc("POST /auth/register", deps.Auth.Register)
	mux.HandleFunc("POST /auth/login", deps.Auth.Login)

	// Every other route needs a valid bearer token.
	protected := func(handler http.HandlerFunc) http.HandlerFunc {
		return requireAuth(deps.Tokens, handler)
	}

	mux.HandleFunc("GET /boards", protected(deps.Boards.List))
	mux.HandleFunc("POST /boards", protected(deps.Boards.Create))
	mux.HandleFunc("GET /boards/{id}", protected(deps.Boards.Get))
	mux.HandleFunc("PUT /boards/{id}", protected(deps.Boards.Update))
	mux.HandleFunc("DELETE /boards/{id}", protected(deps.Boards.Delete))

	mux.HandleFunc("POST /boards/{id}/stages", protected(deps.Stages.Create))
	mux.HandleFunc("PUT /boards/{id}/stages/order", protected(deps.Stages.Reorder))
	mux.HandleFunc("PUT /stages/{id}", protected(deps.Stages.Update))
	mux.HandleFunc("DELETE /stages/{id}", protected(deps.Stages.Delete))

	mux.HandleFunc("POST /stages/{id}/tasks", protected(deps.Tasks.Create))
	mux.HandleFunc("GET /tasks/{id}", protected(deps.Tasks.Get))
	mux.HandleFunc("PUT /tasks/{id}", protected(deps.Tasks.Update))
	mux.HandleFunc("POST /tasks/{id}/move", protected(deps.Tasks.Move))
	mux.HandleFunc("PUT /tasks/{id}/labels", protected(deps.Tasks.ReplaceLabels))
	mux.HandleFunc("DELETE /tasks/{id}", protected(deps.Tasks.Delete))

	mux.HandleFunc("GET /boards/{id}/movements", protected(deps.History.BoardMovements))
	mux.HandleFunc("GET /tasks/{id}/movements", protected(deps.History.TaskMovements))
	mux.HandleFunc("GET /boards/{id}/activity", protected(deps.History.Activity))

	mux.HandleFunc("GET /boards/{id}/metrics", protected(deps.Metrics.Get))
	mux.HandleFunc("GET /priorities", protected(deps.Priorities.List))
	mux.HandleFunc("GET /users", protected(deps.Users.List))
	mux.HandleFunc("GET /auth/me", protected(deps.Auth.Me))
	mux.HandleFunc("POST /boards/{id}/labels", protected(deps.Labels.Create))
	mux.HandleFunc("PUT /labels/{id}", protected(deps.Labels.Update))
	mux.HandleFunc("DELETE /labels/{id}", protected(deps.Labels.Delete))

	if deps.Hub != nil {
		mux.HandleFunc("GET /ws/boards/{id}", deps.Hub.ServeWS(deps.Tokens))
	}

	return securityHeaders(logRequests(cors(deps.Origin, jsonErrors(mux))))
}

// jsonErrors answers unmatched routes and wrong methods with the same error
// envelope as the handlers. The standard mux only produces plain text, so the
// request is replayed against a writer that records the status without sending
// anything, and the real response is written afterwards.
func jsonErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler, pattern := mux.Handler(r)
		if pattern != "" {
			// Dispatch through the mux, not through handler: only ServeHTTP
			// binds the {id} wildcards that PathValue reads.
			mux.ServeHTTP(w, r)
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
