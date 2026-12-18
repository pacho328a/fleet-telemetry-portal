package domain

import "math"

// Zone is a circular geofence.
type Zone struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	RadiusM  float64 `json:"radiusM"`
	Critical bool    `json:"critical"`
}

// DistanceM is the haversine distance in meters.
func DistanceM(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusM = 6_371_000
	rad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat, dLon := rad(lat2-lat1), rad(lon2-lon1)
	a := math.Pow(math.Sin(dLat/2), 2) + math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Pow(math.Sin(dLon/2), 2)
	return 2 * earthRadiusM * math.Asin(math.Min(1, math.Sqrt(a)))
}

// ZoneAt returns the zone containing the point, preferring critical ones.
func ZoneAt(zones []Zone, lat, lon float64) (Zone, bool) {
	var found Zone
	ok := false
	for _, z := range zones {
		if DistanceM(lat, lon, z.Lat, z.Lon) <= z.RadiusM && (!ok || (z.Critical && !found.Critical)) {
			found, ok = z, true
		}
	}
	return found, ok
}
