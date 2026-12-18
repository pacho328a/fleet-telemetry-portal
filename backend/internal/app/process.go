package app

import (
	"context"
	"slices"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

// replayWindow is how much history precedes late data when rebuilding a state.
const replayWindow = 24 * time.Hour

// VehicleTx is one atomic unit of work, exclusive per vehicle.
type VehicleTx interface {
	// InsertNew stores the fixes and returns only the ones not seen before.
	InsertNew(ctx context.Context, positions []domain.Position) ([]domain.Position, error)
	State(ctx context.Context) (domain.VehicleState, error)
	History(ctx context.Context, since time.Time) ([]domain.Position, error)
	SaveState(ctx context.Context, state domain.VehicleState) error
}

// FleetStore persists positions, states and alerts.
type FleetStore interface {
	WithVehicle(ctx context.Context, vehicleID string, fn func(VehicleTx) error) error
	Zones(ctx context.Context) ([]domain.Zone, error)
	States(ctx context.Context) ([]domain.VehicleState, error)
	// SaveAlert reports false if this stop had already been alerted.
	SaveAlert(ctx context.Context, alert domain.Alert) (bool, error)
}

// Update is a change pushed to dashboards.
type Update struct {
	Type  string               `json:"type"`
	State *domain.VehicleState `json:"state,omitempty"`
	Alert *domain.Alert        `json:"alert,omitempty"`
}

// Notifier broadcasts updates. Delivery is best effort: the database is the truth.
type Notifier interface {
	Notify(ctx context.Context, updates ...Update) error
}

// Processor turns raw fixes into vehicle states and alerts.
type Processor struct {
	Store    FleetStore
	Notifier Notifier
	Now      func() time.Time
}

// Handle is idempotent: redelivered fixes change nothing.
func (p Processor) Handle(ctx context.Context, batch []domain.Position) error {
	zones, err := p.Store.Zones(ctx)
	if err != nil {
		return err
	}
	byVehicle := map[string][]domain.Position{}
	for _, pos := range batch {
		byVehicle[pos.VehicleID] = append(byVehicle[pos.VehicleID], pos)
	}

	var updates []Update
	for vehicleID, positions := range byVehicle {
		var changed *domain.VehicleState
		err := p.Store.WithVehicle(ctx, vehicleID, func(tx VehicleTx) error {
			var err error
			changed, err = apply(ctx, tx, positions, zones)
			return err
		})
		if err != nil {
			return err
		}
		if changed != nil {
			updates = append(updates, Update{Type: "state", State: changed})
		}
	}
	if len(updates) > 0 {
		// The data is already durable; a lost notification is repaired by the next one.
		_ = p.Notifier.Notify(ctx, updates...)
	}
	return nil
}

func apply(ctx context.Context, tx VehicleTx, positions []domain.Position, zones []domain.Zone) (*domain.VehicleState, error) {
	fresh, err := tx.InsertNew(ctx, positions)
	if err != nil || len(fresh) == 0 {
		return nil, err
	}
	state, err := tx.State(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(fresh, func(a, b domain.Position) int { return a.RecordedAt.Compare(b.RecordedAt) })

	// Late data can reveal movement inside what looked like one long stop.
	if oldest := fresh[0].RecordedAt; !state.LastSeen.IsZero() && !oldest.After(state.LastSeen) {
		since := oldest
		if state.StoppedSince != nil && state.StoppedSince.Before(since) {
			since = *state.StoppedSince
		}
		history, err := tx.History(ctx, since.Add(-replayWindow))
		if err != nil {
			return nil, err
		}
		state = domain.Replay(history, zones)
	} else {
		for _, pos := range fresh {
			state.Apply(pos, zones)
		}
	}
	return &state, tx.SaveState(ctx, state)
}

// EvaluateAlerts raises the alerts that became due with the passing of time.
func (p Processor) EvaluateAlerts(ctx context.Context) error {
	states, err := p.Store.States(ctx)
	if err != nil {
		return err
	}
	for _, s := range states {
		alert, due := s.DueAlert(p.Now())
		if !due {
			continue
		}
		created, err := p.Store.SaveAlert(ctx, alert)
		if err != nil {
			return err
		}
		if created {
			_ = p.Notifier.Notify(ctx, Update{Type: "alert", Alert: &alert})
		}
	}
	return nil
}
