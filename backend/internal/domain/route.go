package domain

import "time"

const (
	// RouteGap is the silence after which the path in between is unknown, so it
	// is neither drawn nor counted.
	RouteGap = 5 * time.Minute
	// minMoveM filters GPS noise out of the distance of a parked vehicle.
	minMoveM = 15.0
)

// RoutePoint is one point of a travelled path.
type RoutePoint struct {
	At  time.Time `json:"at"`
	Lat float64   `json:"lat"`
	Lon float64   `json:"lon"`
}

// Route is the path of a vehicle, split wherever data is missing.
type Route struct {
	Segments  [][]RoutePoint `json:"segments"`
	DistanceM float64        `json:"distanceM"`
	Total     int            `json:"total"`
	Truncated bool           `json:"truncated"`
}

// BuildRoute expects points ordered by time. The distance uses every point; the
// drawn path keeps about maxDrawn of them, always including segment ends.
func BuildRoute(points []RoutePoint, maxDrawn int) Route {
	route := Route{Segments: [][]RoutePoint{}, Total: len(points)}
	if len(points) == 0 {
		return route
	}
	step := 1
	if maxDrawn > 0 && len(points) > maxDrawn {
		step = (len(points) + maxDrawn - 1) / maxDrawn
	}
	var segment []RoutePoint
	anchor := points[0]
	for i, p := range points {
		starts := i == 0 || p.At.Sub(points[i-1].At) > RouteGap
		ends := i == len(points)-1 || points[i+1].At.Sub(p.At) > RouteGap
		if starts {
			segment, anchor = nil, p
		} else if d := DistanceM(anchor.Lat, anchor.Lon, p.Lat, p.Lon); d >= minMoveM {
			route.DistanceM += d
			anchor = p
		}
		if starts || ends || i%step == 0 {
			segment = append(segment, p)
		}
		if ends {
			route.Segments = append(route.Segments, segment)
		}
	}
	return route
}

// HistorySpan is the period covered by the stored data of a vehicle.
type HistorySpan struct {
	First *time.Time `json:"first"`
	Last  *time.Time `json:"last"`
	Count int        `json:"count"`
}
