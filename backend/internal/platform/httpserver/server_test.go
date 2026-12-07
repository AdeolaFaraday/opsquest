package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AdeolaFaraday/opsquest/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func testConfig() config.Config {
	return config.Config{
		AppName:    "OpsQuest",
		AppVersion: "1.0.0",
		HTTPAddr:   ":8080",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestHealthzAndReadyz(t *testing.T) {
	router := NewRouter(testConfig(), discardLogger())

	tests := []struct {
		name       string
		path       string
		wantStatus string
	}{
		{
			name:       "liveness endpoint",
			path:       "/healthz",
			wantStatus: "ok",
		},
		{
			name:       "readiness endpoint",
			path:       "/readyz",
			wantStatus: "ready",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q, want %q", ct, "application/json")
			}

			var body StatusResponse
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("failed to decode JSON response: %v", err)
			}
			if body.Status != tc.wantStatus {
				t.Errorf("Status = %q, want %q", body.Status, tc.wantStatus)
			}
			if body.Application != "OpsQuest" {
				t.Errorf("Application = %q, want %q", body.Application, "OpsQuest")
			}
			if body.Version != "1.0.0" {
				t.Errorf("Version = %q, want %q", body.Version, "1.0.0")
			}
		})
	}
}

func TestNotFoundAndMethodNotAllowed(t *testing.T) {
	router := NewRouter(testConfig(), discardLogger())

	t.Run("unknown route returns 404 JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/unknown", nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q, want %q", ct, "application/json")
		}
		var body ErrorResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode JSON error: %v", err)
		}
		if body.Error != "not found" {
			t.Errorf("Error = %q, want %q", body.Error, "not found")
		}
	})

	t.Run("disallowed method returns 405 JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q, want %q", ct, "application/json")
		}
		var body ErrorResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode JSON error: %v", err)
		}
		if body.Error != "method not allowed" {
			t.Errorf("Error = %q, want %q", body.Error, "method not allowed")
		}
	})
}

func TestRequestIDHeader(t *testing.T) {
	router := NewRouter(testConfig(), discardLogger())

	t.Run("generates request ID header when absent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Header().Get(middleware.RequestIDHeader) == "" {
			t.Fatalf("expected %s response header to be set", middleware.RequestIDHeader)
		}
	})

	t.Run("preserves incoming request ID header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set(middleware.RequestIDHeader, "req-12345")
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if got := rec.Header().Get(middleware.RequestIDHeader); got != "req-12345" {
			t.Fatalf("%s = %q, want %q", middleware.RequestIDHeader, got, "req-12345")
		}
	})
}

func TestPanicRecovery(t *testing.T) {
	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	router := NewRouter(testConfig(), log).(chi.Router)
	router.Get("/panic", func(w http.ResponseWriter, r *http.Request) {
		panic("unexpected failure")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "unexpected failure") {
		t.Fatalf("response leaked internal panic message: %s", rec.Body.String())
	}
}

func TestRequestLogging(t *testing.T) {
	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	router := NewRouter(testConfig(), log)

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	var entry map[string]any
	if err := json.Unmarshal(logBuf.Bytes(), &entry); err != nil {
		t.Fatalf("failed to parse log line %q: %v", logBuf.String(), err)
	}

	if entry["method"] != http.MethodGet {
		t.Errorf("log method = %v, want %q", entry["method"], http.MethodGet)
	}
	if entry["path"] != "/readyz" {
		t.Errorf("log path = %v, want %q", entry["path"], "/readyz")
	}
	if status, ok := entry["status"].(float64); !ok || int(status) != http.StatusOK {
		t.Errorf("log status = %v, want %d", entry["status"], http.StatusOK)
	}
	if _, ok := entry["duration"]; !ok {
		t.Errorf("expected log entry to include duration, got %v", entry)
	}
	if reqID, ok := entry["request_id"].(string); !ok || reqID == "" {
		t.Errorf("expected non-empty request_id in log entry, got %v", entry["request_id"])
	}
}

func TestWriteJSONMarshalError(t *testing.T) {
	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	rec := httptest.NewRecorder()

	// Channels cannot be marshaled to JSON.
	writeJSON(rec, http.StatusOK, make(chan int), log)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", ct, "application/json")
	}

	var body ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode JSON error: %v", err)
	}
	if body.Error != "internal server error" {
		t.Errorf("Error = %q, want %q", body.Error, "internal server error")
	}
	if !strings.Contains(logBuf.String(), "failed to marshal JSON response") {
		t.Errorf("expected marshal error to be logged, got %q", logBuf.String())
	}
}
