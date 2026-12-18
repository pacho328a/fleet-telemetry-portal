// Package domain contains the fleet monitoring rules. It depends only on the standard library.
package domain

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"
)

// ErrInvalidPosition marks data that must never be retried.
var ErrInvalidPosition = errors.New("invalid position")

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// MaxClockSkew is how far in the future a device clock may be.
const MaxClockSkew = 2 * time.Minute

// Position is one GPS fix reported by a vehicle.
type Position struct {
	EventID    string    `json:"eventId"`
	VehicleID  string    `json:"vehicleId"`
	RecordedAt time.Time `json:"recordedAt"`
	Lat        float64   `json:"lat"`
	Lon        float64   `json:"lon"`
	SpeedKmh   float64   `json:"speedKmh"`
}

// ReceivedPosition is a stored fix with the moment the platform got it, which
// differs from RecordedAt when a device syncs after being offline.
type ReceivedPosition struct {
	Position
	ReceivedAt time.Time `json:"receivedAt"`
}

// Validate checks the fix against the reception time.
func (p Position) Validate(now time.Time) error {
	fail := func(msg string) error { return fmt.Errorf("%w: %s", ErrInvalidPosition, msg) }
	switch {
	case !idPattern.MatchString(p.EventID):
		return fail("eventId")
	case !idPattern.MatchString(p.VehicleID):
		return fail("vehicleId")
	case p.RecordedAt.IsZero() || p.RecordedAt.After(now.Add(MaxClockSkew)):
		return fail("recordedAt")
	case math.IsNaN(p.Lat) || p.Lat < -90 || p.Lat > 90:
		return fail("lat")
	case math.IsNaN(p.Lon) || p.Lon < -180 || p.Lon > 180:
		return fail("lon")
	case math.IsNaN(p.SpeedKmh) || p.SpeedKmh < 0 || p.SpeedKmh > 300:
		return fail("speedKmh")
	}
	return nil
}
