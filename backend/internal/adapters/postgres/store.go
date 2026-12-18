// Package postgres implements persistence on TimescaleDB.
package postgres

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/app"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

//go:embed schema.sql
var schema string

// Store is the TimescaleDB implementation of app.FleetStore.
type Store struct{ pool *pgxpool.Pool }

// Open waits for the database and applies the schema.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	for {
		if err = migrate(ctx, pool); err == nil {
			return &Store{pool}, nil
		}
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, errors.Join(ctx.Err(), err)
		case <-time.After(2 * time.Second):
		}
	}
}

// migrate is serialized with an advisory lock: several services start at once.
func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(7413)"); err != nil {
		return err
	}
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(7413)") }()
	_, err = conn.Exec(ctx, schema)
	return err
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// WithVehicle runs fn in a transaction holding a per-vehicle lock.
func (s *Store) WithVehicle(ctx context.Context, vehicleID string, fn func(app.VehicleTx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", vehicleID); err != nil {
			return err
		}
		return fn(vehicleTx{tx, vehicleID})
	})
}

type vehicleTx struct {
	tx pgx.Tx
	id string
}

func (v vehicleTx) InsertNew(ctx context.Context, positions []domain.Position) ([]domain.Position, error) {
	n := len(positions)
	at, ids := make([]time.Time, n), make([]string, n)
	lats, lons, speeds := make([]float64, n), make([]float64, n), make([]float64, n)
	for i, p := range positions {
		at[i], ids[i], lats[i], lons[i], speeds[i] = p.RecordedAt, p.EventID, p.Lat, p.Lon, p.SpeedKmh
	}
	rows, err := v.tx.Query(ctx, `
		INSERT INTO positions (vehicle_id, recorded_at, event_id, lat, lon, speed_kmh)
		SELECT $1, * FROM unnest($2::timestamptz[], $3::text[], $4::float8[], $5::float8[], $6::float8[])
		ON CONFLICT DO NOTHING
		RETURNING event_id, vehicle_id, recorded_at, lat, lon, speed_kmh`,
		v.id, at, ids, lats, lons, speeds)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPosition)
}

func scanPosition(row pgx.CollectableRow) (p domain.Position, err error) {
	err = row.Scan(&p.EventID, &p.VehicleID, &p.RecordedAt, &p.Lat, &p.Lon, &p.SpeedKmh)
	return p, err
}

func (v vehicleTx) History(ctx context.Context, since time.Time) ([]domain.Position, error) {
	rows, err := v.tx.Query(ctx, `
		SELECT event_id, vehicle_id, recorded_at, lat, lon, speed_kmh
		FROM positions WHERE vehicle_id = $1 AND recorded_at >= $2 ORDER BY recorded_at`, v.id, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPosition)
}

const stateColumns = `vehicle_id, lat, lon, speed_kmh, last_seen, stopped_since, anchor_lat, anchor_lon, zone_id, zone_name, critical`

func scanState(row pgx.CollectableRow) (s domain.VehicleState, err error) {
	err = row.Scan(&s.VehicleID, &s.Lat, &s.Lon, &s.SpeedKmh, &s.LastSeen, &s.StoppedSince,
		&s.AnchorLat, &s.AnchorLon, &s.ZoneID, &s.ZoneName, &s.Critical)
	return s, err
}

func (v vehicleTx) State(ctx context.Context) (domain.VehicleState, error) {
	rows, err := v.tx.Query(ctx, "SELECT "+stateColumns+" FROM vehicle_state WHERE vehicle_id = $1", v.id)
	if err != nil {
		return domain.VehicleState{}, err
	}
	state, err := pgx.CollectExactlyOneRow(rows, scanState)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.VehicleState{}, nil
	}
	return state, err
}

func (v vehicleTx) SaveState(ctx context.Context, s domain.VehicleState) error {
	_, err := v.tx.Exec(ctx, `
		INSERT INTO vehicle_state (`+stateColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (vehicle_id) DO UPDATE SET
			lat=$2, lon=$3, speed_kmh=$4, last_seen=$5, stopped_since=$6,
			anchor_lat=$7, anchor_lon=$8, zone_id=$9, zone_name=$10, critical=$11`,
		s.VehicleID, s.Lat, s.Lon, s.SpeedKmh, s.LastSeen, s.StoppedSince,
		s.AnchorLat, s.AnchorLon, s.ZoneID, s.ZoneName, s.Critical)
	return err
}

// Zones lists the configured geofences.
func (s *Store) Zones(ctx context.Context) ([]domain.Zone, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, lat, lon, radius_m, critical FROM zones ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (z domain.Zone, err error) {
		err = row.Scan(&z.ID, &z.Name, &z.Lat, &z.Lon, &z.RadiusM, &z.Critical)
		return z, err
	})
}

// States returns the latest state of every vehicle.
func (s *Store) States(ctx context.Context) ([]domain.VehicleState, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+stateColumns+" FROM vehicle_state ORDER BY vehicle_id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanState)
}

// SaveAlert stores an alert once per stop.
func (s *Store) SaveAlert(ctx context.Context, a domain.Alert) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO alerts (vehicle_id, stopped_since, zone_id, zone_name, raised_at)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
		a.VehicleID, a.StoppedSince, a.ZoneID, a.ZoneName, a.RaisedAt)
	return tag.RowsAffected() == 1, err
}

// Alerts returns the most recent alerts.
func (s *Store) Alerts(ctx context.Context, limit int) ([]domain.Alert, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT vehicle_id, zone_id, zone_name, stopped_since, raised_at
		FROM alerts ORDER BY raised_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (a domain.Alert, err error) {
		err = row.Scan(&a.VehicleID, &a.ZoneID, &a.ZoneName, &a.StoppedSince, &a.RaisedAt)
		return a, err
	})
}

// Received returns the latest fixes of a vehicle in order of arrival.
func (s *Store) Received(ctx context.Context, vehicleID string, limit int) ([]domain.ReceivedPosition, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT event_id, vehicle_id, recorded_at, lat, lon, speed_kmh, ingested_at
		FROM positions WHERE vehicle_id = $1 ORDER BY ingested_at DESC, recorded_at DESC LIMIT $2`, vehicleID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p domain.ReceivedPosition, err error) {
		err = row.Scan(&p.EventID, &p.VehicleID, &p.RecordedAt, &p.Lat, &p.Lon, &p.SpeedKmh, &p.ReceivedAt)
		return p, err
	})
}

// History tells the period for which there is data about a vehicle.
func (s *Store) History(ctx context.Context, vehicleID string) (h domain.HistorySpan, err error) {
	err = s.pool.QueryRow(ctx, "SELECT min(recorded_at), max(recorded_at), count(*) FROM positions WHERE vehicle_id = $1",
		vehicleID).Scan(&h.First, &h.Last, &h.Count)
	return h, err
}

// RoutePoints returns the path of a vehicle between two instants, oldest first.
func (s *Store) RoutePoints(ctx context.Context, vehicleID string, from, to time.Time, limit int) ([]domain.RoutePoint, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT recorded_at, lat, lon FROM positions
		WHERE vehicle_id = $1 AND recorded_at BETWEEN $2 AND $3 ORDER BY recorded_at LIMIT $4`, vehicleID, from, to, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p domain.RoutePoint, err error) {
		err = row.Scan(&p.At, &p.Lat, &p.Lon)
		return p, err
	})
}
