package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/AdeolaFaraday/opsquest/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// StatusResponse is the standard JSON payload for health and readiness endpoints.
// Struct tags (`json:"..."`) tell encoding/json what key names to output,
// since Go exported fields must start with a capital letter.
type StatusResponse struct {
	Status      string `json:"status"`
	Application string `json:"application"`
	Version     string `json:"version"`
}

// ErrorResponse is the standard JSON payload for HTTP error responses.
type ErrorResponse struct {
	Error string `json:"error"`
}

// New constructs an *http.Server configured with the Chi router and sensible timeouts.
// Think of this like creating an http.createServer(app) instance in Node.js.
func New(cfg config.Config, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           NewRouter(cfg, log),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// NewRouter builds the Chi router with middleware and application routes
// (similar to setting up an Express `app = express()` with `app.use(...)` and `app.get(...)`).
// Kept separate from New so tests can pass requests directly to the router
// without opening a real network port.
func NewRouter(cfg config.Config, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}

	r := chi.NewRouter()

	// Middleware runs in order on every request (just like Express app.use):
	r.Use(middleware.RequestID) // Generates or reads X-Request-Id and stores it in r.Context().
	r.Use(requestIDHeader)      // Copies that request ID onto the outgoing response header.
	r.Use(requestLogger(log))   // Logs method, path, status, bytes, and duration after the handler runs.
	r.Use(middleware.Recoverer) // Catches panics (like an Express error boundary) so one bad request doesn't crash the server.

	// Custom JSON handlers for unknown routes (404) and wrong HTTP verbs (405).
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, ErrorResponse{Error: "not found"}, log)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusMethodNotAllowed, ErrorResponse{Error: "method not allowed"}, log)
	})

	// Route registrations: liveness (/healthz) and readiness (/readyz).
	r.Get("/healthz", livenessHandler(cfg, log))
	r.Get("/readyz", readinessHandler(cfg, log))

	return r
}

// livenessHandler returns a handler function (a closure that captures cfg and log).
// In Go, `http.HandlerFunc` is the equivalent of `(req, res) => { ... }` in Express:
// `w` (http.ResponseWriter) is `res`, and `r` (*http.Request) is `req`.
func livenessHandler(cfg config.Config, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, StatusResponse{
			Status:      "ok",
			Application: cfg.AppName,
			Version:     cfg.AppVersion,
		}, log)
	}
}

// readinessHandler reports whether the service is ready to accept traffic.
// Dependency checks (e.g. PostgreSQL) can be added here when introduced.
func readinessHandler(cfg config.Config, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, StatusResponse{
			Status:      "ready",
			Application: cfg.AppName,
			Version:     cfg.AppVersion,
		}, log)
	}
}

// writeJSON serializes payload to JSON (similar to `res.status(status).json(payload)` in Express).
// We marshal to bytes BEFORE writing headers/status so if JSON encoding fails,
// we haven't sent a partial 200 response yet and can cleanly return a 500 error.
func writeJSON(w http.ResponseWriter, status int, payload any, log *slog.Logger) {
	data, err := json.Marshal(payload)
	if err != nil {
		log.Error("failed to marshal JSON response", slog.String("error", err.Error()))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		if _, writeErr := w.Write([]byte(`{"error":"internal server error"}` + "\n")); writeErr != nil {
			log.Error("failed to write error response", slog.String("error", writeErr.Error()))
		}
		return
	}

	data = append(data, '\n')
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		log.Error("failed to write JSON response", slog.String("error", err.Error()))
	}
}

// requestIDHeader is a middleware (like `(req, res, next) => { ... next(); }` in Express)
// that sets the X-Request-Id header on the response before the handler writes the body.
func requestIDHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reqID := middleware.GetReqID(r.Context()); reqID != "" {
			w.Header().Set(middleware.RequestIDHeader, reqID)
		}
		next.ServeHTTP(w, r) // Calls the next middleware or route handler (like `next()` in Express).
	})
}

// requestLogger wraps each request to measure duration and capture the HTTP status code.
func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			// WrapResponseWriter records the status code & bytes written by downstream handlers.
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			log.Info("http request",
				slog.String("request_id", middleware.GetReqID(r.Context())),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", ww.Status()),
				slog.Int("bytes", ww.BytesWritten()),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}
