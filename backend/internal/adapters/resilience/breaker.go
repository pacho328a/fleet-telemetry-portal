// Package resilience wraps remote calls in circuit breakers.
package resilience

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/sony/gobreaker/v2"
)

// ErrOpen is returned without calling the dependency while the circuit is open.
var ErrOpen = errors.New("circuit open")

// Breaker protects one dependency.
type Breaker struct {
	cb *gobreaker.CircuitBreaker[any]
}

// New opens after 5 consecutive failures and probes again after cooldown.
func New(name string, cooldown time.Duration) *Breaker {
	return &Breaker{gobreaker.NewCircuitBreaker[any](gobreaker.Settings{
		Name:        name,
		Timeout:     cooldown,
		MaxRequests: 1,
		ReadyToTrip: func(c gobreaker.Counts) bool { return c.ConsecutiveFailures >= 5 },
		// A caller hanging up says nothing about the health of the dependency.
		IsExcluded: func(err error) bool { return errors.Is(err, context.Canceled) },
		OnStateChange: func(name string, from, to gobreaker.State) {
			slog.Warn("circuit breaker", "name", name, "from", from.String(), "to", to.String())
		},
	})}
}

// Do runs fn through the breaker.
func (b *Breaker) Do(fn func() error) error {
	_, err := b.cb.Execute(func() (any, error) { return nil, fn() })
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return ErrOpen
	}
	return err
}

// State is "closed", "half-open" or "open".
func (b *Breaker) State() string { return b.cb.State().String() }
