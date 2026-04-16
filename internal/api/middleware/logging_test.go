package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/api/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogging_InjectsRequestID(t *testing.T) {
	var capturedRID string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedRID = middleware.RequestID(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := middleware.Logging(log)(inner)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	assert.NotEmpty(t, capturedRID, "request_id must be injected into context")
	assert.Len(t, capturedRID, 36, "request_id should be UUID-formatted (36 chars)")
}

func TestLogging_LogsExpectedFields(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := middleware.Logging(log)(inner)

	req := httptest.NewRequest(http.MethodPost, "/v1/documents", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	// Parse the JSON log line.
	var entry map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))

	assert.Equal(t, "POST", entry["method"])
	assert.Equal(t, "/v1/documents", entry["path"])
	assert.Equal(t, float64(201), entry["status_code"])
	assert.NotEmpty(t, entry["request_id"])
	assert.NotNil(t, entry["latency_ms"])
}

func TestLogging_DefaultStatus200(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Write body without explicit WriteHeader → implicit 200.
		_, _ = w.Write([]byte("ok"))
	})

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := middleware.Logging(log)(inner)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	var entry map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
	assert.Equal(t, float64(200), entry["status_code"])
}

func TestLogging_CapturesErrorStatus(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := middleware.Logging(log)(inner)

	req := httptest.NewRequest(http.MethodGet, "/fail", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	var entry map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
	assert.Equal(t, float64(500), entry["status_code"])
}

func TestLogging_UniqueRequestIDs(t *testing.T) {
	var ids []string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ids = append(ids, middleware.RequestID(r.Context()))
		w.WriteHeader(http.StatusOK)
	})

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := middleware.Logging(log)(inner)

	for i := 0; i < 50; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}

	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		assert.False(t, seen[id], "duplicate request_id: %s", id)
		seen[id] = true
	}
}
