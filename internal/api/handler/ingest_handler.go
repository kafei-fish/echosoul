package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/LiXiaolong/echosoul/internal/api/dto"
	"github.com/LiXiaolong/echosoul/internal/usecase/ingest"
)

func newIngestHandler(uc *ingest.IngestUseCase) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req dto.IngestRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "invalid request body"})
			return
		}

		if req.Title == "" || req.Content == "" {
			writeJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "title and content are required"})
			return
		}

		result, err := uc.Execute(r.Context(), ingest.IngestRequest{
			Title:   req.Title,
			Content: req.Content,
			Source:  req.Source,
		})
		if err != nil {
			slog.ErrorContext(r.Context(), "ingest failed", "error", err)
			writeJSON(w, http.StatusInternalServerError, dto.ErrorResponse{Error: "Internal Server Error"})
			return
		}

		writeJSON(w, http.StatusCreated, dto.IngestResponse{
			DocumentID:    result.DocumentID,
			FragmentCount: result.FragmentCount,
			EmbeddingDim:  result.EmbeddingDim,
		})
	}
}
