CREATE TABLE devices (
    id                 BIGSERIAL PRIMARY KEY,
    device_id          TEXT NOT NULL UNIQUE,
    latitude           DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude          DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    last_temperature_c DOUBLE PRECISION,
    last_humidity_pct  DOUBLE PRECISION,
    last_seen_at       TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE telemetry (
    id            BIGSERIAL PRIMARY KEY,
    device_id     TEXT NOT NULL REFERENCES devices (device_id) ON DELETE CASCADE,
    recorded_at   TIMESTAMPTZ NOT NULL,
    temperature_c DOUBLE PRECISION NOT NULL CHECK (temperature_c BETWEEN -80 AND 80),
    humidity_pct  DOUBLE PRECISION NOT NULL CHECK (humidity_pct BETWEEN 0 AND 100),
    latitude      DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude     DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    received_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Serves both duplicate suppression (ON CONFLICT DO NOTHING) and the
-- (device_id, recorded_at DESC) range scan used by the history endpoint:
-- PostgreSQL walks a b-tree index backwards at the same cost, so no separate
-- DESC index is created.
CREATE UNIQUE INDEX telemetry_device_recorded_at_key ON telemetry (device_id, recorded_at);

CREATE INDEX telemetry_recorded_at_idx ON telemetry (recorded_at DESC);

CREATE INDEX devices_last_seen_at_idx ON devices (last_seen_at DESC NULLS LAST);
