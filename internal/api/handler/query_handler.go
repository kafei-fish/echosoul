package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/LiXiaolong/echosoul/internal/api/dto"
	"github.com/LiXiaolong/echosoul/internal/usecase/query"
)

func newQueryHandler(uc *query.QueryUseCase) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req dto.QueryRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "invalid request body"})
			return
		}

		if req.Question == "" {
			writeJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "question is required"})
			return
		}

		req.ApplyDefaults()

		result, err := uc.Execute(r.Context(), query.QueryRequest{
			Question:  req.Question,
			TopK:      req.TopK,
			MaxTokens: req.MaxTokens,
		})
		if err != nil {
			slog.ErrorContext(r.Context(), "query failed", "error", err)
			writeJSON(w, http.StatusInternalServerError, dto.ErrorResponse{Error: "Internal Server Error"})
			return
		}

		writeJSON(w, http.StatusOK, dto.QueryResponse{
			Answer:    result.Answer,
			Sources:   result.Sources,
			LatencyMs: result.LatencyMs,
		})
	}
}
