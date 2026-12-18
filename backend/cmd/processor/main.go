// Command processor consumes positions, keeps vehicle states and raises alerts.
package main

import (
	"context"
	"log"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/kafkabus"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/adapters/postgres"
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
	if err := kafkabus.EnsureTopics(ctx, config.Brokers()); err != nil {
		log.Fatal(err)
	}
	producer, err := kafkabus.NewProducer(config.Brokers())
	if err != nil {
		log.Fatal(err)
	}
	defer producer.Close()
	processor := app.Processor{Store: store, Notifier: producer, Now: time.Now}

	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := processor.EvaluateAlerts(ctx); err != nil && ctx.Err() == nil {
					slog.Error("alerts", "err", err)
				}
			}
		}
	}()

	slog.Info("processor started")
	if err := kafkabus.ConsumePositions(ctx, config.Brokers(), "processor", producer, processor.Handle); err != nil {
		log.Fatal(err)
	}
}
