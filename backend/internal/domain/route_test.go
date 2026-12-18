package domain

import (
	"testing"
	"time"
)

func point(second int, lat float64) RoutePoint {
	return RoutePoint{At: t0.Add(time.Duration(second) * time.Second), Lat: lat, Lon: -74}
}

func TestRouteSplitsOnGapsAndDoesNotCountThem(t *testing.T) {
	// About 111 m, then 11 minutes of silence and a jump of 11 km.
	r := BuildRoute([]RoutePoint{point(0, 4.600), point(5, 4.601), point(665, 4.700), point(670, 4.701)}, 100)
	if len(r.Segments) != 2 || r.DistanceM < 215 || r.DistanceM > 230 {
		t.Fatalf("segments=%d distance=%.0f", len(r.Segments), r.DistanceM)
	}
}

func TestParkedNoiseAddsNoDistance(t *testing.T) {
	var points []RoutePoint
	for i := range 100 {
		points = append(points, point(i*5, 4.6+float64(i%2)*0.00005)) // about 5 m of jitter
	}
	if r := BuildRoute(points, 1000); r.DistanceM != 0 {
		t.Fatalf("distance %.0f", r.DistanceM)
	}
}

func TestThinningKeepsEndsAndFullDistance(t *testing.T) {
	var points []RoutePoint
	for i := range 1000 {
		points = append(points, point(i*5, 4.6+float64(i)*0.0002))
	}
	full, thin := BuildRoute(points, 0), BuildRoute(points, 100)
	drawn := thin.Segments[0]
	if len(drawn) > 102 || drawn[0] != points[0] || drawn[len(drawn)-1] != points[999] || thin.DistanceM != full.DistanceM {
		t.Fatalf("drawn=%d total=%d", len(drawn), thin.Total)
	}
}
