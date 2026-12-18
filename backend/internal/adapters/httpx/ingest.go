package httpx

import (
	"crypto/subtle"
	"log/slog"
	"net/http"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/resilience"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/app"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

// MaxBatch is the largest number of fixes accepted per request.
const MaxBatch = 500

// IngestHandler accepts batches of fixes. 202 means durably queued on the bus.
func IngestHandler(service app.Ingest, breaker *resilience.Breaker, apiKey string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "busBreaker": breaker.State()})
	})
	mux.HandleFunc("POST /v1/positions", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-API-Key")), []byte(apiKey)) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid API key")
			return
		}
		var body struct {
			Positions []domain.Position `json:"positions"`
		}
		if !readJSON(w, r, 1<<20, &body) {
			return
		}
		if len(body.Positions) == 0 || len(body.Positions) > MaxBatch {
			writeError(w, http.StatusBadRequest, "positions must have between 1 and 500 items")
			return
		}
		var result app.IngestResult
		err := breaker.Do(func() (err error) {
			result, err = service.Do(r.Context(), body.Positions)
			return err
		})
		if err != nil {
			// The client keeps its queue and retries; duplicates are harmless.
			slog.Error("publish", "err", err)
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusServiceUnavailable, "event bus unavailable")
			return
		}
		writeJSON(w, http.StatusAccepted, result)
	})
	return mux
}
