// Package config reads settings from the environment.
package config

import (
	"os"
	"strings"
)

// Get returns the variable or a local development default.
func Get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// Brokers is the Kafka bootstrap list.
func Brokers() []string { return strings.Split(Get("KAFKA_BROKERS", "localhost:19092"), ",") }

// DatabaseURL points to TimescaleDB.
func DatabaseURL() string {
	return Get("DATABASE_URL", "postgres://fleet:fleet@localhost:5433/fleet?sslmode=disable")
}
