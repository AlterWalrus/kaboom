package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// maxBodyBytes caps request bodies; every payload in this API is small.
const maxBodyBytes = 1 << 20

// decodeJSON reads the request body into dst and answers 400 when the payload
// is malformed. It returns false when a response has already been written.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		RespondError(w, http.StatusBadRequest, CodeValidationError, map[string]any{
			"reason": "invalid_json",
		})
		return false
	}

	return true
}

// pathID extracts a numeric path parameter. It answers 404 when the value
// cannot be an id, because no such resource can exist.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	value, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || value <= 0 {
		RespondError(w, http.StatusNotFound, CodeNotFound, nil)
		return 0, false
	}
	return value, true
}

// respondField answers a 400 with the field that failed boundary validation.
// reason is a stable English code such as required or too_long.
func respondField(w http.ResponseWriter, field, reason string) {
	RespondError(w, http.StatusBadRequest, CodeValidationError, map[string]any{
		"field":  field,
		"reason": reason,
	})
}
