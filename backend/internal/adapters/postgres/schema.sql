CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE TABLE IF NOT EXISTS positions (
    vehicle_id  text             NOT NULL,
    recorded_at timestamptz      NOT NULL,
    event_id    text             NOT NULL,
    lat         double precision NOT NULL,
    lon         double precision NOT NULL,
    speed_kmh   real             NOT NULL,
    ingested_at timestamptz      NOT NULL DEFAULT now(),
    -- Idempotency key. Timescale requires the partition column in unique indexes.
    PRIMARY KEY (vehicle_id, recorded_at, event_id)
);
SELECT create_hypertable('positions', 'recorded_at', chunk_time_interval => INTERVAL '1 day', if_not_exists => TRUE);
ALTER TABLE positions SET (timescaledb.compress, timescaledb.compress_segmentby = 'vehicle_id', timescaledb.compress_orderby = 'recorded_at DESC');
SELECT add_compression_policy('positions', INTERVAL '7 days', if_not_exists => TRUE);
SELECT add_retention_policy('positions', INTERVAL '90 days', if_not_exists => TRUE);

CREATE INDEX IF NOT EXISTS positions_reception ON positions (vehicle_id, ingested_at DESC);

-- One row per vehicle: dashboards and the agent never scan the history.
CREATE TABLE IF NOT EXISTS vehicle_state (
    vehicle_id    text PRIMARY KEY,
    lat           double precision NOT NULL,
    lon           double precision NOT NULL,
    speed_kmh     real             NOT NULL,
    last_seen     timestamptz      NOT NULL,
    stopped_since timestamptz,
    anchor_lat    double precision NOT NULL DEFAULT 0,
    anchor_lon    double precision NOT NULL DEFAULT 0,
    zone_id       text             NOT NULL DEFAULT '',
    zone_name     text             NOT NULL DEFAULT '',
    critical      boolean          NOT NULL DEFAULT false
);

CREATE TABLE IF NOT EXISTS zones (
    id       text PRIMARY KEY,
    name     text             NOT NULL,
    lat      double precision NOT NULL,
    lon      double precision NOT NULL,
    radius_m double precision NOT NULL,
    critical boolean          NOT NULL
);
INSERT INTO zones VALUES
    ('puerto-seco',  'Puerto seco Fontibón',   4.6735, -74.1450, 600, true),
    ('aeropuerto',   'Carga aeropuerto',       4.6980, -74.1400, 700, true),
    ('corabastos',   'Corabastos',             4.6300, -74.1560, 500, true),
    ('patio-norte',  'Patio norte',            4.7600, -74.0450, 400, false)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS alerts (
    vehicle_id    text        NOT NULL,
    stopped_since timestamptz NOT NULL,
    zone_id       text        NOT NULL,
    zone_name     text        NOT NULL,
    raised_at     timestamptz NOT NULL,
    PRIMARY KEY (vehicle_id, stopped_since)
);
