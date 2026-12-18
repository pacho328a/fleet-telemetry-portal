// Command api serves the dashboard.
package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/httpx"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/kafkabus"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/postgres"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/resilience"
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
	if err := kafkabus.EnsureTopics(ctx, config.Brokers()); err != nil {
		log.Fatal(err)
	}
	hub := httpx.NewHub()
	go func() {
		if err := kafkabus.ConsumeUpdates(ctx, config.Brokers(), hub.Broadcast); err != nil {
			log.Fatal(err)
		}
	}()

	api := httpx.API{
		Queries:   store,
		Hub:       hub,
		AgentURL:  config.Get("AGENT_URL", "http://localhost:8092"),
		Agent:     resilience.New("agent", 15*time.Second),
		Client:    &http.Client{Timeout: 100 * time.Second},
		WebOrigin: config.Get("WEB_ORIGIN", "http://localhost:3000"),
	}
	if err := httpx.Serve(ctx, config.Get("ADDR", ":8091"), api.Handler()); err != nil {
		log.Fatal(err)
	}
}
