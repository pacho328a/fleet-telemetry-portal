package domain

import (
	"slices"
	"time"
)

const (
	// StoppedSpeedKmh is the speed below which a vehicle counts as stopped.
	StoppedSpeedKmh = 3.0
	// StopRadiusM bounds GPS drift: moving farther than this ends a stop.
	StopRadiusM = 60.0
	// AlertAfter is how long a stop in a critical zone lasts before alerting.
	AlertAfter = 20 * time.Minute
	// MaxSilence is the longest gap across which a stop is assumed to continue.
	MaxSilence = 30 * time.Minute
)

// VehicleState is the latest known situation of a vehicle.
type VehicleState struct {
	VehicleID    string     `json:"vehicleId"`
	Lat          float64    `json:"lat"`
	Lon          float64    `json:"lon"`
	SpeedKmh     float64    `json:"speedKmh"`
	LastSeen     time.Time  `json:"lastSeen"`
	StoppedSince *time.Time `json:"stoppedSince,omitempty"`
	// AnchorLat and AnchorLon are where the current stop began.
	AnchorLat float64 `json:"-"`
	AnchorLon float64 `json:"-"`
	ZoneID    string  `json:"zoneId,omitempty"`
	ZoneName  string  `json:"zoneName,omitempty"`
	Critical  bool    `json:"critical"`
}

// Apply folds a fix into the state. It reports false, leaving the state
// untouched, when the fix is not newer than what is already known.
func (s *VehicleState) Apply(p Position, zones []Zone) bool {
	if !s.LastSeen.IsZero() && !p.RecordedAt.After(s.LastSeen) {
		return false
	}
	silent := !s.LastSeen.IsZero() && p.RecordedAt.Sub(s.LastSeen) > MaxSilence

	switch {
	case p.SpeedKmh >= StoppedSpeedKmh:
		s.StoppedSince = nil
	case s.StoppedSince == nil || silent || DistanceM(s.AnchorLat, s.AnchorLon, p.Lat, p.Lon) > StopRadiusM:
		since := p.RecordedAt
		s.StoppedSince, s.AnchorLat, s.AnchorLon = &since, p.Lat, p.Lon
	}

	s.VehicleID, s.Lat, s.Lon, s.SpeedKmh, s.LastSeen = p.VehicleID, p.Lat, p.Lon, p.SpeedKmh, p.RecordedAt
	z, _ := ZoneAt(zones, p.Lat, p.Lon)
	s.ZoneID, s.ZoneName, s.Critical = z.ID, z.Name, z.Critical
	return true
}

// Replay rebuilds a state from history, in any order.
func Replay(history []Position, zones []Zone) VehicleState {
	ordered := slices.Clone(history)
	slices.SortFunc(ordered, func(a, b Position) int { return a.RecordedAt.Compare(b.RecordedAt) })
	var s VehicleState
	for _, p := range ordered {
		s.Apply(p, zones)
	}
	return s
}

// StoppedFor is how long the vehicle has been stopped as of now.
func (s VehicleState) StoppedFor(now time.Time) time.Duration {
	if s.StoppedSince == nil {
		return 0
	}
	return now.Sub(*s.StoppedSince)
}

// Alert is raised once per stop in a critical zone.
type Alert struct {
	VehicleID    string    `json:"vehicleId"`
	ZoneID       string    `json:"zoneId"`
	ZoneName     string    `json:"zoneName"`
	StoppedSince time.Time `json:"stoppedSince"`
	RaisedAt     time.Time `json:"raisedAt"`
}

// DueAlert returns the alert the state warrants, if any. A vehicle that went
// silent is not alerted: there is no evidence it is still there.
func (s VehicleState) DueAlert(now time.Time) (Alert, bool) {
	if !s.Critical || s.StoppedFor(now) < AlertAfter || now.Sub(s.LastSeen) > MaxSilence {
		return Alert{}, false
	}
	return Alert{VehicleID: s.VehicleID, ZoneID: s.ZoneID, ZoneName: s.ZoneName, StoppedSince: *s.StoppedSince, RaisedAt: now}, true
}
