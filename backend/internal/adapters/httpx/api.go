package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/resilience"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

// Queries is the read side used by the dashboard.
type Queries interface {
	States(ctx context.Context) ([]domain.VehicleState, error)
	Alerts(ctx context.Context, limit int) ([]domain.Alert, error)
	Zones(ctx context.Context) ([]domain.Zone, error)
	Received(ctx context.Context, vehicleID string, limit int) ([]domain.ReceivedPosition, error)
	History(ctx context.Context, vehicleID string) (domain.HistorySpan, error)
	RoutePoints(ctx context.Context, vehicleID string, from, to time.Time, limit int) ([]domain.RoutePoint, error)
}

// API serves snapshots, the live stream and the chat gateway to the agent.
type API struct {
	Queries   Queries
	Hub       *Hub
	AgentURL  string
	Agent     *resilience.Breaker
	Client    *http.Client
	WebOrigin string
}

// Handler builds the routes.
func (a API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "agentBreaker": a.Agent.State()})
	})
	mux.HandleFunc("GET /v1/vehicles", query(a.Queries.States))
	mux.HandleFunc("GET /v1/vehicles/{id}/positions", func(w http.ResponseWriter, r *http.Request) {
		query(func(ctx context.Context) ([]domain.ReceivedPosition, error) {
			return a.Queries.Received(ctx, r.PathValue("id"), 100)
		})(w, r)
	})
	mux.HandleFunc("GET /v1/vehicles/{id}/history", a.history)
	mux.HandleFunc("GET /v1/vehicles/{id}/route", a.route)
	mux.HandleFunc("GET /v1/zones", query(a.Queries.Zones))
	mux.HandleFunc("GET /v1/alerts", query(func(ctx context.Context) ([]domain.Alert, error) {
		return a.Queries.Alerts(ctx, 50)
	}))
	mux.Handle("GET /v1/stream", a.Hub)
	mux.HandleFunc("POST /v1/chat", a.chat)
	return a.cors(mux)
}

func query[T any](fn func(context.Context) ([]T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := fn(r.Context())
		if err != nil {
			slog.Error("query", "err", err)
			writeError(w, http.StatusInternalServerError, "query failed")
			return
		}
		if items == nil {
			items = []T{}
		}
		writeJSON(w, http.StatusOK, items)
	}
}

func (a API) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", a.WebOrigin)
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// chat proxies to the agent service. While the circuit is open the dashboard
// answers at once instead of piling up requests on a slow model.
func (a API) chat(w http.ResponseWriter, r *http.Request) {
	// Requiring JSON forces a preflight, so other sites cannot post to this endpoint.
	if r.Header.Get("Content-Type") != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "application/json required")
		return
	}
	var body struct {
		Question string `json:"question"`
	}
	if !readJSON(w, r, 4096, &body) {
		return
	}
	payload, _ := json.Marshal(body)
	var status int
	var answer []byte
	err := a.Agent.Do(func() error {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, a.AgentURL+"/v1/ask", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := a.Client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		status = res.StatusCode
		answer, err = io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if err != nil {
			return err
		}
		// 429 means busy, not broken.
		if status >= 500 {
			return fmt.Errorf("agent returned %d", status)
		}
		return nil
	})
	if errors.Is(err, resilience.ErrOpen) || (err != nil && status == 0) {
		slog.Warn("agent unavailable", "err", err)
		writeError(w, http.StatusServiceUnavailable, "El asistente no está disponible. El mapa y las alertas siguen funcionando.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(answer)
}
