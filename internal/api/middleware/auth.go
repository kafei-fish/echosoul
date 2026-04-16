package middleware

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Auth returns middleware that validates requests against the given API key.
// It checks the Authorization: Bearer <key> header first, then falls back
// to the X-API-Key header. On failure it responds with 401 and a JSON body.
func Auth(apiKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := extractKey(r)
			if key == "" || key != apiKey {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error": "unauthorized",
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractKey(r *http.Request) string {
	// Bearer token
	if auth := r.Header.Get("Authorization"); auth != "" {
		if after, ok := strings.CutPrefix(auth, "Bearer "); ok {
			return after
		}
	}
	// X-API-Key header
	return r.Header.Get("X-API-Key")
}
