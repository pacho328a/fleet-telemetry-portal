package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/resilience"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/app"
)

// AgentHandler exposes the agent. A local model serves few requests at once, so
// extra ones are turned away instead of queued.
func AgentHandler(agent app.Agent, llm *resilience.Breaker, concurrency int, timeout time.Duration) http.Handler {
	slots := make(chan struct{}, concurrency)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "llmBreaker": llm.State()})
	})
	mux.HandleFunc("POST /v1/ask", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Question string `json:"question"`
		}
		if !readJSON(w, r, 4096, &body) {
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			writeError(w, http.StatusTooManyRequests, "El asistente está ocupado, intenta en unos segundos.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		answer, err := agent.Ask(ctx, body.Question)
		switch {
		case errors.Is(err, app.ErrBadQuestion):
			writeError(w, http.StatusBadRequest, err.Error())
		case err != nil:
			slog.Error("ask", "err", err)
			writeError(w, http.StatusBadGateway, "El modelo no respondió.")
		default:
			writeJSON(w, http.StatusOK, answer)
		}
	})
	return mux
}

// GuardedLLM puts the model behind a circuit breaker.
type GuardedLLM struct {
	LLM     app.LLM
	Breaker *resilience.Breaker
}

// Chat implements app.LLM.
func (g GuardedLLM) Chat(ctx context.Context, messages []app.Message, tools []app.ToolSpec) (reply app.Message, err error) {
	err = g.Breaker.Do(func() (err error) {
		reply, err = g.LLM.Chat(ctx, messages, tools)
		return err
	})
	return reply, err
}
