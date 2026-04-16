package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LiXiaolong/echosoul/internal/usecase/ingest"
	"github.com/LiXiaolong/echosoul/internal/usecase/query"
)

// NewRouter assembles the chi router with all routes and middleware.
//
//   - GET  /health               — public, no auth
//   - POST /v1/documents         — requires auth + logging
//   - POST /v1/query             — requires auth + logging
func NewRouter(
	ingestUC *ingest.IngestUseCase,
	queryUC *query.QueryUseCase,
	authMW func(http.Handler) http.Handler,
	logMW func(http.Handler) http.Handler,
) http.Handler {
	r := chi.NewRouter()

	// Public endpoints.
	r.Get("/health", healthHandler)

	// Authenticated API group.
	r.Group(func(api chi.Router) {
		api.Use(logMW)
		api.Use(authMW)
		api.Post("/v1/documents", newIngestHandler(ingestUC))
		api.Post("/v1/query", newQueryHandler(queryUC))
	})

	return r
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
