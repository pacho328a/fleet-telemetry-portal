package domain

import (
	"errors"
	"testing"
	"time"
)

var (
	t0    = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	zones = []Zone{{ID: "z1", Name: "Puerto", Lat: 4.6, Lon: -74.08, RadiusM: 500, Critical: true}}
)

func fix(minute int, speed, lat float64) Position {
	return Position{EventID: "e", VehicleID: "v1", RecordedAt: t0.Add(time.Duration(minute) * time.Minute), Lat: lat, Lon: -74.08, SpeedKmh: speed}
}

func TestStopAccumulatesAndAlerts(t *testing.T) {
	var s VehicleState
	for m := 0; m <= 25; m += 5 {
		s.Apply(fix(m, 0, 4.6), zones)
	}
	now := t0.Add(25 * time.Minute)
	if got := s.StoppedFor(now); got != 25*time.Minute {
		t.Fatalf("stopped for %v", got)
	}
	if _, ok := s.DueAlert(now); !ok {
		t.Fatal("expected an alert")
	}
}

func TestLateFixDoesNotRewindState(t *testing.T) {
	var s VehicleState
	s.Apply(fix(10, 40, 4.7), zones)
	if s.Apply(fix(5, 0, 4.6), zones) || s.Lat != 4.7 || s.StoppedSince != nil {
		t.Fatalf("state rewound: %+v", s)
	}
}

// A vehicle left and came back while offline: replay must restart the stop.
func TestReplayFindsMovementHiddenInLateData(t *testing.T) {
	s := Replay([]Position{fix(0, 0, 4.6), fix(30, 0, 4.6), fix(15, 50, 4.65)}, zones)
	if !s.StoppedSince.Equal(t0.Add(30 * time.Minute)) {
		t.Fatalf("stopped since %v", s.StoppedSince)
	}
}

func TestDriftKeepsStopAndDisplacementEndsIt(t *testing.T) {
	var s VehicleState
	s.Apply(fix(0, 0, 4.6), zones)
	s.Apply(fix(1, 1, 4.60010), zones) // about 11 m of GPS noise
	if !s.StoppedSince.Equal(t0) {
		t.Fatal("drift reset the stop")
	}
	s.Apply(fix(2, 1, 4.601), zones) // about 110 m
	if s.StoppedSince.Equal(t0) {
		t.Fatal("displacement kept the old stop")
	}
}

func TestSilentVehicleIsNotAlerted(t *testing.T) {
	var s VehicleState
	s.Apply(fix(0, 0, 4.6), zones)
	if _, ok := s.DueAlert(t0.Add(2 * time.Hour)); ok {
		t.Fatal("alerted without evidence")
	}
}

func TestValidate(t *testing.T) {
	ok := fix(0, 10, 4.6)
	if err := ok.Validate(t0); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Position){
		"lat":    func(p *Position) { p.Lat = 91 },
		"speed":  func(p *Position) { p.SpeedKmh = -1 },
		"future": func(p *Position) { p.RecordedAt = t0.Add(time.Hour) },
		"id":     func(p *Position) { p.VehicleID = "a b" },
	} {
		p := ok
		mutate(&p)
		if err := p.Validate(t0); !errors.Is(err, ErrInvalidPosition) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
