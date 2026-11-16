package http

import "net/http"

// cors answers browser preflights and tags responses with the headers the
// frontend needs. Only allowedOrigin is accepted, so the dev server keeps
// working while other origins stay blocked by the browser.
func cors(allowedOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			// Any cached response depends on the Origin header from now on.
			w.Header().Add("Vary", "Origin")

			if origin == allowedOrigin {
				w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
			}
		}

		// A preflight carries no body and must never reach the router, which
		// only knows the real methods.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
