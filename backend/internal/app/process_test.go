package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

var t0 = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type memory struct {
	positions map[string]domain.Position
	state     domain.VehicleState
	alerts    map[time.Time]bool
	notified  []Update
}

func newMemory() *memory {
	return &memory{positions: map[string]domain.Position{}, alerts: map[time.Time]bool{}}
}

func (m *memory) WithVehicle(_ context.Context, _ string, fn func(VehicleTx) error) error {
	return fn(m)
}
func (m *memory) Zones(context.Context) ([]domain.Zone, error) {
	return []domain.Zone{{ID: "z", Name: "Puerto", Lat: 4.6, Lon: -74, RadiusM: 500, Critical: true}}, nil
}
func (m *memory) States(context.Context) ([]domain.VehicleState, error) {
	return []domain.VehicleState{m.state}, nil
}
func (m *memory) SaveAlert(_ context.Context, a domain.Alert) (bool, error) {
	created := !m.alerts[a.StoppedSince]
	m.alerts[a.StoppedSince] = true
	return created, nil
}
func (m *memory) InsertNew(_ context.Context, in []domain.Position) (out []domain.Position, _ error) {
	for _, p := range in {
		if _, seen := m.positions[p.EventID]; !seen {
			m.positions[p.EventID] = p
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *memory) State(context.Context) (domain.VehicleState, error) { return m.state, nil }
func (m *memory) History(_ context.Context, since time.Time) (out []domain.Position, _ error) {
	for _, p := range m.positions {
		if !p.RecordedAt.Before(since) {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *memory) SaveState(_ context.Context, s domain.VehicleState) error { m.state = s; return nil }
func (m *memory) Notify(_ context.Context, u ...Update) error {
	m.notified = append(m.notified, u...)
	return nil
}

func fix(id string, minute int, speed float64) domain.Position {
	return domain.Position{EventID: id, VehicleID: "v1", RecordedAt: t0.Add(time.Duration(minute) * time.Minute), Lat: 4.6, Lon: -74, SpeedKmh: speed}
}

func TestRedeliveryIsIgnored(t *testing.T) {
	m := newMemory()
	p := Processor{Store: m, Notifier: m, Now: func() time.Time { return t0 }}
	for range 3 {
		if err := p.Handle(context.Background(), []domain.Position{fix("a", 0, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.positions) != 1 || len(m.notified) != 1 {
		t.Fatalf("positions=%d notifications=%d", len(m.positions), len(m.notified))
	}
}

func TestLateBatchRebuildsStop(t *testing.T) {
	m := newMemory()
	p := Processor{Store: m, Notifier: m, Now: func() time.Time { return t0 }}
	ctx := context.Background()
	_ = p.Handle(ctx, []domain.Position{fix("a", 0, 0), fix("c", 20, 0)})
	_ = p.Handle(ctx, []domain.Position{fix("b", 10, 50)}) // synced afterwards
	if got := *m.state.StoppedSince; !got.Equal(t0.Add(20 * time.Minute)) {
		t.Fatalf("stopped since %v", got)
	}
}

func TestAlertIsRaisedOnce(t *testing.T) {
	m := newMemory()
	p := Processor{Store: m, Notifier: m, Now: func() time.Time { return t0.Add(25 * time.Minute) }}
	ctx := context.Background()
	_ = p.Handle(ctx, []domain.Position{fix("a", 0, 0), fix("b", 25, 0)})
	_ = p.EvaluateAlerts(ctx)
	_ = p.EvaluateAlerts(ctx)
	alerts := 0
	for _, u := range m.notified {
		if u.Type == "alert" {
			alerts++
		}
	}
	if alerts != 1 {
		t.Fatalf("alerts=%d", alerts)
	}
}

type failing struct{}

func (failing) PublishPositions(context.Context, []domain.Position) error { return errors.New("down") }

func TestIngestRejectsBadFixesAndSurfacesBusFailure(t *testing.T) {
	s := Ingest{Publisher: failing{}, Now: func() time.Time { return t0 }}
	bad := fix("bad", 0, -1)
	res, err := s.Do(context.Background(), []domain.Position{bad})
	if err != nil || len(res.Rejected) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, err := s.Do(context.Background(), []domain.Position{fix("ok", 0, 0)}); err == nil {
		t.Fatal("bus failure hidden")
	}
}
