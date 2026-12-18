// Command agent answers natural language questions about the fleet.
package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/httpx"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/llm"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/postgres"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/resilience"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/app"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	store, err := postgres.Open(ctx, config.DatabaseURL())
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	breaker := resilience.New("llm", 15*time.Second)
	model := httpx.GuardedLLM{Breaker: breaker, LLM: llm.Ollama{
		BaseURL: config.Get("OLLAMA_URL", "http://localhost:11434"),
		Model:   config.Get("OLLAMA_MODEL", "llama3.1"),
		HTTP:    &http.Client{Timeout: 80 * time.Second},
	}}
	agent := app.Agent{LLM: model, Fleet: store, Now: time.Now}
	handler := httpx.AgentHandler(agent, breaker, 2, 90*time.Second)
	if err := httpx.Serve(ctx, config.Get("ADDR", ":8092"), handler); err != nil {
		log.Fatal(err)
	}
}
