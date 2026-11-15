package handlers

import (
	"encoding/json"
	"net/http"
)

// respondJSON writes payload as JSON with the given status code.
func respondJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		http.Error(w, `{"error":"could not encode response"}`, http.StatusInternalServerError)
	}
}
