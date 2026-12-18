// Command ingest receives positions over HTTP and publishes them to the bus.
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/httpx"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/kafkabus"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/resilience"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/app"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	key := config.Get("INGEST_API_KEY", "")
	if key == "" {
		log.Fatal("INGEST_API_KEY is required")
	}
	if err := kafkabus.EnsureTopics(ctx, config.Brokers()); err != nil {
		log.Fatal(err)
	}
	producer, err := kafkabus.NewProducer(config.Brokers())
	if err != nil {
		log.Fatal(err)
	}
	defer producer.Close()

	handler := httpx.IngestHandler(app.Ingest{Publisher: producer, Now: time.Now},
		resilience.New("event-bus", 10*time.Second), key)
	if err := httpx.Serve(ctx, config.Get("ADDR", ":8090"), handler); err != nil {
		log.Fatal(err)
	}
}
