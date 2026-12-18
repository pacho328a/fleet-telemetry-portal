// Package app holds the use cases and the ports they need.
package app

import (
	"context"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

// PositionPublisher hands fixes to the event bus.
type PositionPublisher interface {
	PublishPositions(ctx context.Context, positions []domain.Position) error
}

// Rejection explains why one fix of a batch was not accepted.
type Rejection struct {
	Index   int    `json:"index"`
	EventID string `json:"eventId"`
	Reason  string `json:"reason"`
}

// IngestResult reports the outcome of a batch.
type IngestResult struct {
	Accepted int         `json:"accepted"`
	Rejected []Rejection `json:"rejected"`
}

// Ingest validates batches and publishes the good fixes. One bad fix must not
// block the rest, or an offline device could never drain its queue.
type Ingest struct {
	Publisher PositionPublisher
	Now       func() time.Time
}

// Do returns an error only when the whole batch should be retried.
func (s Ingest) Do(ctx context.Context, batch []domain.Position) (IngestResult, error) {
	result := IngestResult{Rejected: []Rejection{}}
	valid := make([]domain.Position, 0, len(batch))
	now := s.Now()
	for i, p := range batch {
		if err := p.Validate(now); err != nil {
			result.Rejected = append(result.Rejected, Rejection{Index: i, EventID: p.EventID, Reason: err.Error()})
			continue
		}
		valid = append(valid, p)
	}
	if len(valid) > 0 {
		if err := s.Publisher.PublishPositions(ctx, valid); err != nil {
			return IngestResult{}, err
		}
	}
	result.Accepted = len(valid)
	return result, nil
}
