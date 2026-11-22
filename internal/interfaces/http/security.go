package http

import "net/http"

// securityHeaders adds the small set of response headers that harden a JSON API
// against the browser: responses cannot be sniffed as another type, and the API
// cannot be embedded in a frame.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
