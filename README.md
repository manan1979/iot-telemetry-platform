# IoT Telemetry & Live Monitoring Platform

[![CI](https://github.com/manan1979/iot-telemetry-platform/actions/workflows/ci.yml/badge.svg)](https://github.com/manan1979/iot-telemetry-platform/actions/workflows/ci.yml)

An end-to-end IoT telemetry pipeline: simulated sensors publish over MQTT, a Go
backend validates and persists every reading in PostgreSQL, and a React
dashboard shows the fleet live on a map with one-hour history charts.

Three independently runnable deliverables:

| Deliverable | What it is | Runs standalone |
| --- | --- | --- |
| `simulator/` | Go MQTT device simulator (1–5 devices) | Yes — needs only a broker |
| `backend/` | Go REST + WebSocket API with MQTT ingestion | Yes — needs PostgreSQL + a broker |
| `frontend/` | React + TypeScript monitoring dashboard | Yes — needs the backend |

## 1. Architecture

```mermaid
flowchart TD
    subgraph SIM["Simulator (Go)"]
        D1["sensor-001<br/>goroutine"]
        D2["sensor-002<br/>goroutine"]
        D3["sensor-00N<br/>goroutine"]
    end

    BROKER{{"Public MQTT broker<br/>broker.emqx.io:1883"}}

    subgraph BE["Backend (Go)"]
        SUB["MQTT subscriber<br/>iot-assessment/{ns}/devices/+/telemetry"]
        QUEUE["Bounded ingest queue"]
        WORK["Worker pool<br/>validate → persist → publish"]
        HUB["WebSocket hub"]
        API["REST handlers<br/>chi + middleware"]
    end

    PG[("PostgreSQL<br/>devices + telemetry")]
    UI["React dashboard<br/>map · cards · charts"]

    D1 & D2 & D3 -->|"MQTT publish, QoS 1, every 5s"| BROKER
    BROKER -->|"MQTT subscribe, QoS 1"| SUB
    SUB -->|"copy payload, never block the callback"| QUEUE
    QUEUE --> WORK
    WORK -->|"transactional upsert + insert"| PG
    WORK -->|"only after a successful insert"| HUB
    HUB -->|"telemetry.update events"| UI
    UI -->|"GET /api/v1/devices, /telemetry?from&to"| API
    API -->|"indexed range scan"| PG
```

Live path: MQTT → validation → PostgreSQL → WebSocket → dashboard.
Historical path: dashboard → REST → PostgreSQL.

A reading is broadcast **only after** it has been validated and committed, so
the dashboard never shows data the database does not have.

## 2. Technology stack

**Backend** — Go 1.25, chi router, `github.com/eclipse/paho.mqtt.golang`,
`jackc/pgx/v5` (pool), `gorilla/websocket`, `log/slog`, embedded SQL migrations.

**Frontend** — React 18, TypeScript (strict), Vite 6, Tailwind CSS 3,
React Leaflet 4 + Leaflet 1.9, Recharts 2, TanStack Query 5, Vitest +
Testing Library.

**Infrastructure** — Docker multi-stage builds, Docker Compose, PostgreSQL 17,
nginx (unprivileged) for the built frontend, public EMQX broker by default.

## 3. Repository structure

```
iot-telemetry-platform/
├── simulator/
│   ├── cmd/simulator/            entrypoint, signal handling
│   └── internal/
│       ├── config/               env parsing + validation
│       ├── device/               random-walk sensor model, publish loop
│       ├── mqttclient/           paho wrapper (connect, publish, close)
│       └── telemetry/            wire payload type
├── backend/
│   ├── cmd/api/                  wiring + graceful shutdown
│   ├── migrations/               0001_init.sql (embedded in the binary)
│   ├── migrations.go             embed.FS for the SQL above
│   └── internal/
│       ├── config/               env parsing + validation
│       ├── domain/               telemetry/device types, validation, topics
│       ├── database/             pgx pool, readiness wait, migration runner
│       ├── repository/           SQL for devices and telemetry
│       ├── service/              ingestion pipeline, device/history queries
│       ├── mqttingest/           subscriber, worker pool, reconnection
│       ├── websocket/            hub, client pumps, upgrade handler
│       └── httpapi/              router, handlers, middleware
├── frontend/
│   └── src/
│       ├── api/                  fetch client, query hooks, query keys
│       ├── components/           Card, StatCard, StatusBadge, states…
│       ├── features/
│       │   ├── dashboard/        page composition, summary cards
│       │   ├── devices/          map, list, detail panel
│       │   └── telemetry/        live provider, Recharts charts
│       ├── hooks/                useWebSocket, useClock
│       ├── layouts/              AppShell (sidebar + top bar)
│       ├── types/                shared API types
│       └── utils/                formatting, telemetry merge logic
├── .github/workflows/ci.yml      Go race tests + frontend + image builds
├── docker-compose.yml
├── Makefile                      up / test / smoke / logs wrappers
├── .env.example
└── README.md
```

## 4. Prerequisites

- Docker 24+ with Compose v2 (for the containerised path), **or**
- Go 1.25+, Node.js 20+, PostgreSQL 16+ (for the local path)
- Outbound TCP to `broker.emqx.io:1883`

## 5. Environment configuration

Copy the template and pick a **unique namespace** — the default broker is
public, and the namespace is the only thing isolating your telemetry from
everyone else's:

```bash
cp .env.example .env
# edit MQTT_NAMESPACE, e.g. MQTT_NAMESPACE=manan-2026-12
```

Key variables (full list with defaults in `.env.example`):

| Variable | Used by | Default | Purpose |
| --- | --- | --- | --- |
| `MQTT_BROKER_URL` | backend, simulator | `tcp://broker.emqx.io:1883` | Broker address (`ssl://…:8883` for TLS) |
| `MQTT_NAMESPACE` | backend, simulator | — (**required** in Compose) | Topic namespace isolation |
| `MQTT_QOS` | backend | `1` | Subscription QoS |
| `MQTT_INGEST_WORKERS` / `_QUEUE_SIZE` | backend | `4` / `1024` | Ingestion pool and backpressure buffer |
| `SIM_DEVICE_COUNT` | simulator | `3` (max `5`) | Concurrent simulated devices |
| `SIM_PUBLISH_INTERVAL` | simulator | `5s` | Publish cadence |
| `SIM_LAT_MIN/MAX`, `SIM_LON_MIN/MAX` | simulator | Bengaluru box | Device placement bounds |
| `SIM_TEMP_*`, `SIM_HUMIDITY_*` | simulator | 15–40 °C, 25–95 % | Sensor ranges and per-tick drift |
| `DATABASE_URL` | backend | — (**required**) | PostgreSQL DSN |
| `DEVICE_ONLINE_THRESHOLD` | backend | `20s` | Online/offline cutoff |
| `TELEMETRY_DEFAULT_WINDOW` / `_MAX_WINDOW` | backend | `1h` / `24h` | History defaults and guardrail |
| `TELEMETRY_DEFAULT_LIMIT` / `_MAX_LIMIT` | backend | `1000` / `5000` | Page size limits |
| `CORS_ALLOWED_ORIGINS` | backend | `http://localhost:5173` | Allowed browser origins (REST **and** WebSocket) |
| `WS_PING_INTERVAL` / `WS_PONG_TIMEOUT` | backend | `20s` / `60s` | Heartbeat and read deadline |
| `WS_CLIENT_BUFFER_SIZE` | backend | `256` | Per-client outbound buffer before a slow consumer is dropped |
| `VITE_API_BASE_URL` | frontend | `http://localhost:8080` | API origin, **baked in at build time** |
| `VITE_DEVICE_ONLINE_THRESHOLD_MS` | frontend | `20000` | Client-side online cutoff (mirror the backend value) |
| `VITE_MAX_CHART_POINTS` | frontend | `1200` | In-memory chart retention per device |

No secrets are committed; `.env` is git-ignored.

## 6. Run with Docker Compose

```bash
cp .env.example .env            # then set MQTT_NAMESPACE
docker compose up --build
```

Or through the Makefile, which wraps the same commands:

```bash
make up        # create .env if missing, build and start everything
make smoke     # hit health, devices and history on the running stack
make logs      # follow backend and simulator logs
make test      # every suite: Go race tests plus frontend typecheck/test/build
make down      # stop (make clean also drops the database volume)
make help      # list all targets
```

- Dashboard: http://localhost:3000
- API: http://localhost:8080/api/v1/health
- PostgreSQL: `localhost:5432` (volume `postgres-data`)

Published ports are configurable (`FRONTEND_PORT`, `BACKEND_PORT`,
`POSTGRES_PORT`) for hosts where those are already taken. Moving the backend
port also means updating `VITE_API_BASE_URL` and `CORS_ALLOWED_ORIGINS`, then
rebuilding the frontend image — Vite inlines the API origin at build time.

The backend waits for the `postgres` health check before starting and applies
its migrations itself. The simulator depends on nothing but the broker.

Useful variations:

```bash
docker compose up -d postgres backend frontend   # platform only, no traffic
docker compose up simulator                      # start publishing
docker compose logs -f backend                   # ingestion logs
docker compose down -v                           # remove data volume too
```

## 7. Run locally without Docker

```bash
# 1. PostgreSQL
createdb iot_telemetry

# 2. Backend (applies migrations on boot)
cd backend
DATABASE_URL="postgres://$USER@localhost:5432/iot_telemetry?sslmode=disable" \
MQTT_NAMESPACE="my-unique-ns" HTTP_ADDR=":8080" LOG_FORMAT=text \
go run ./cmd/api

# 3. Simulator (separate shell)
cd simulator
MQTT_NAMESPACE="my-unique-ns" SIM_DEVICE_COUNT=3 LOG_FORMAT=text \
go run ./cmd/simulator

# 4. Dashboard (separate shell)
cd frontend
npm install
VITE_API_BASE_URL=http://localhost:8080 npm run dev     # http://localhost:5173
```

### Running the simulator on its own

The simulator has no dependency on the backend, the database, or the
dashboard — it only needs a broker:

```bash
cd simulator
MQTT_BROKER_URL=tcp://broker.emqx.io:1883 \
MQTT_NAMESPACE=my-unique-ns \
SIM_DEVICE_COUNT=5 SIM_PUBLISH_INTERVAL=2s \
SIM_LAT_MIN=12.90 SIM_LAT_MAX=13.05 SIM_LON_MIN=77.50 SIM_LON_MAX=77.70 \
LOG_LEVEL=debug LOG_FORMAT=text go run ./cmd/simulator
```

Observe it with any MQTT client:

```bash
mosquitto_sub -h broker.emqx.io -t 'iot-assessment/my-unique-ns/devices/+/telemetry' -v
```

`SIM_RANDOM_SEED` pins device placement and the random walk, which makes runs
reproducible.

## 8. MQTT topics and payload

Publish topic (one per device):

```
iot-assessment/{MQTT_NAMESPACE}/devices/{DEVICE_ID}/telemetry
```

Backend subscription:

```
iot-assessment/{MQTT_NAMESPACE}/devices/+/telemetry
```

Payload:

```json
{
  "device_id": "sensor-001",
  "timestamp": "2026-12-01T09:15:00Z",
  "temperature_c": 24.6,
  "humidity_pct": 58.2,
  "location": { "latitude": 12.9716, "longitude": 77.5946 }
}
```

Validation applied before anything is stored:

| Field | Rule |
| --- | --- |
| `device_id` | required, matches `^[a-z0-9][a-z0-9_-]{1,63}$`, **must equal the device id in the topic** |
| `timestamp` | required, RFC3339, ≤ 2 min in the future, ≤ 24 h old |
| `temperature_c` | required, finite, −80…80 |
| `humidity_pct` | required, finite, 0…100 |
| `location.latitude` | required, finite, −90…90 |
| `location.longitude` | required, finite, −180…180 |

Missing fields are rejected rather than defaulted, so a legitimate `0.0`
reading is still accepted. Every problem in a payload is reported in one
joined error instead of failing on the first one.

## 9. REST API

Base path `/api/v1`. Successful responses are `{"data": …}`; errors are
`{"error": {"code": …, "message": …}}`. All timestamps are UTC RFC3339.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/health` | Component status; `503` when PostgreSQL is unreachable |
| GET | `/devices` | Fleet plus summary counters |
| GET | `/devices/{deviceID}` | One device; `404` when unknown |
| GET | `/devices/{deviceID}/telemetry` | History; `from`, `to`, `limit`, `offset` |
| GET | `/devices/{deviceID}/telemetry/latest` | Newest reading for a device |
| GET | `/telemetry/latest` | Newest reading for every device (one query) |
| GET | `/ws` | WebSocket upgrade |

Status codes: `200`, `400` (`invalid_device_id`, `invalid_query_parameter`,
`invalid_range`), `404` (`device_not_found`, `not_found`), `405`, `500`, `503`.

### `GET /api/v1/devices`

```json
{
  "data": {
    "devices": [
      {
        "device_id": "sensor-001",
        "location": { "latitude": 13.067998, "longitude": 77.601649 },
        "last_temperature_c": 28.3,
        "last_humidity_pct": 69,
        "last_seen_at": "2026-12-05T09:22:35Z",
        "created_at": "2026-12-05T09:21:30.512Z",
        "updated_at": "2026-12-05T09:22:35.118Z",
        "status": "online"
      }
    ],
    "summary": {
      "total_devices": 3,
      "online_devices": 3,
      "offline_devices": 0,
      "average_temperature_c": 27.4,
      "average_humidity_pct": 62.2
    }
  }
}
```

Averages cover online devices only — a device that stopped reporting hours ago
should not drag the fleet average around.

### `GET /api/v1/devices/{id}/telemetry`

Query parameters:

- `from`, `to` — RFC3339. Defaults: `to = now`, `from = to − TELEMETRY_DEFAULT_WINDOW` (1 h).
  Supplying only `to` shifts the whole default window.
- `limit` (default 1000, max 5000), `offset` (default 0).
- Ranges wider than `TELEMETRY_MAX_WINDOW` (24 h) are rejected with `invalid_range`.

```json
{
  "data": {
    "device_id": "sensor-001",
    "from": "2026-12-05T08:21:52Z",
    "to": "2026-12-05T09:21:52Z",
    "count": 5,
    "has_more": false,
    "readings": [
      {
        "device_id": "sensor-001",
        "timestamp": "2026-12-05T09:21:30Z",
        "temperature_c": 28.5,
        "humidity_pct": 70,
        "location": { "latitude": 13.067998, "longitude": 77.601649 },
        "received_at": "2026-12-05T09:21:30.371Z"
      }
    ]
  }
}
```

Readings come back oldest-first for direct charting, but the index is scanned
newest-first internally so a `limit` keeps the most recent readings. `has_more`
is derived by fetching one extra row — no `COUNT(*)` on the time series.

## 10. WebSocket API

```
GET /api/v1/ws        (Origin must be listed in CORS_ALLOWED_ORIGINS)
```

Server → client events:

```json
{
  "type": "telemetry.update",
  "data": {
    "device_id": "sensor-001",
    "timestamp": "2026-12-01T09:15:00Z",
    "temperature_c": 24.6,
    "humidity_pct": 58.2,
    "location": { "latitude": 12.9716, "longitude": 77.5946 }
  }
}
```

Behaviour:

- One event per **newly persisted** reading. Duplicates (QoS 1 redelivery) and
  rejected payloads produce no event.
- The server pings every `WS_PING_INTERVAL`; a client that fails to pong within
  `WS_PONG_TIMEOUT` is disconnected and cleaned up.
- Each client has a `WS_CLIENT_BUFFER_SIZE` outbound buffer. If it fills, that
  client is dropped rather than slowing ingestion for everyone else.
- Clients are read-only; inbound frames are consumed only to drive the
  heartbeat.

## 11. Database schema and indexing

```sql
devices(
  id BIGSERIAL PK,
  device_id TEXT UNIQUE NOT NULL,
  latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
  longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
  last_temperature_c DOUBLE PRECISION,
  last_humidity_pct DOUBLE PRECISION,
  last_seen_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
)

telemetry(
  id BIGSERIAL PK,
  device_id TEXT NOT NULL REFERENCES devices(device_id) ON DELETE CASCADE,
  recorded_at TIMESTAMPTZ NOT NULL,
  temperature_c DOUBLE PRECISION NOT NULL CHECK (temperature_c BETWEEN -80 AND 80),
  humidity_pct DOUBLE PRECISION NOT NULL CHECK (humidity_pct BETWEEN 0 AND 100),
  latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
  longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
  received_at TIMESTAMPTZ NOT NULL DEFAULT now()
)
```

Indexes and why:

| Index | Purpose |
| --- | --- |
| `telemetry_device_recorded_at_key` — **unique** `(device_id, recorded_at)` | Idempotency for QoS 1 redelivery (`ON CONFLICT DO NOTHING`) **and** the index that serves the device history range scan |
| `telemetry_recorded_at_idx` `(recorded_at DESC)` | Fleet-wide time queries and retention/cleanup jobs |
| `devices_last_seen_at_idx` `(last_seen_at DESC NULLS LAST)` | Ordering/filtering devices by freshness |
| `devices.device_id` unique | Natural key used by the FK and every lookup |

A separate `(device_id, recorded_at DESC)` index is deliberately **not**
created: PostgreSQL scans a b-tree backwards at the same cost, so the unique
index already covers `ORDER BY recorded_at DESC`, and a second index would only
add write amplification on the hot insert path.

Notes:

- The column is `recorded_at` (device clock) and distinct from `received_at`
  (server clock); the API exposes `recorded_at` as `timestamp`.
- `CHECK` constraints repeat the application's validation ranges as a last line
  of defence.
- Schema changes live in `backend/migrations/*.sql`, are embedded in the binary,
  and run under a PostgreSQL advisory lock so concurrent replicas cannot race.
  Nothing is auto-created from Go structs.

## 12. Testing

`make test` runs all of the following; the individual commands are:

```bash
# Backend: unit + concurrency tests (no infrastructure required)
cd backend && go test -race ./...

# Backend: also run the repository and full-pipeline integration tests
createdb iot_telemetry_test
TEST_DATABASE_URL="postgres://$USER@localhost:5432/iot_telemetry_test?sslmode=disable" \
  go test -race ./...

# Simulator
cd simulator && go test -race ./...

# Frontend
cd frontend && npm run typecheck && npm test && npm run build
```

What is covered:

- **Simulator** — config validation, fixed GPS placement, bounded smooth drift,
  payload schema, seeded reproducibility, per-device goroutine lifecycle,
  goroutine-leak check on cancellation, publish-failure tolerance.
- **Domain** — every validation rule, malformed JSON, topic parsing and
  namespace isolation, topic/payload device-id mismatch, online/offline
  boundaries, fleet summary maths.
- **Ingestion** — persist-then-broadcast ordering, duplicate suppression, no
  broadcast when the write fails, concurrent messages under `-race`.
- **Repository** (needs `TEST_DATABASE_URL`) — deadlock retry classification,
  transactional device upsert,
  duplicate rejection, out-of-order readings not regressing device state,
  history ordering/window/pagination, `DISTINCT ON` latest-per-device,
  concurrent inserts.
- **WebSocket hub** — broadcast fan-out, registration/unregistration, slow
  consumer eviction, shutdown closing clients, origin policy, heartbeat pings,
  event schema, concurrent clients and broadcasts under `-race`.
- **MQTT subscriber** — queue hand-off, payload copying, overflow drop instead
  of blocking, queue drain on stop, idempotent stop, non-blocking start when the
  broker is down.
- **HTTP API** — every endpoint, envelope shape, parameter validation, 404/405,
  CORS policy, panic recovery, health degradation modes.
- **Full pipeline** (needs `TEST_DATABASE_URL`) — payload → validation →
  PostgreSQL → hub → live WebSocket frame → REST read-back.
- **Frontend** — merge/dedup/trim logic, status ageing, summary maths,
  formatters, WebSocket reconnection with backoff and unmount cleanup, cache
  patching from live events, dashboard loading/empty/error states, device
  selection, chart rendering, view switching.

### Verified against the live public broker

Run locally against `broker.emqx.io` (3–5 devices): 104 messages ingested with
0 dropped, REST endpoints returning the live fleet, WebSocket clients receiving
`telemetry.update` frames, deliberately malformed publishes rejected (malformed
JSON, topic/payload mismatch, out-of-range temperature, invalid latitude, bad
timestamp, missing field), a duplicate suppressed, a foreign namespace ignored,
and both processes shutting down cleanly on `SIGTERM`.

Continuous integration runs the same checks on every push: both Go modules
(`gofmt`, `go vet`, `go test -race`) with a real PostgreSQL service container,
the frontend (typecheck, tests, production build), and a build of all three
images.

### Verified under Docker Compose

Full stack built and run (`postgres`, `backend`, `frontend`, `simulator`), all
four containers reporting healthy. Verified in a real browser against the
compose stack: live map with per-device temperature/humidity bubbles, summary
cards, device selection opening the hour-long temperature and humidity charts,
and chart points growing purely from WebSocket events — over three minutes of
streaming the dashboard issued exactly one `/devices` and one
`/telemetry` request. A `docker compose restart backend` was survived: the
dashboard reconnected on its own and resynced both queries over REST. Image
sizes: simulator 23 MB, backend 35 MB, frontend 83 MB.

## 13. Troubleshooting

| Symptom | Cause / fix |
| --- | --- |
| Dashboard shows "Waiting for the first telemetry message" | Simulator not running, or it uses a different `MQTT_NAMESPACE` than the backend. Compare both. |
| Connection pill stuck on "Reconnecting" | Backend down, or the browser origin is missing from `CORS_ALLOWED_ORIGINS` (the WebSocket upgrade enforces it and returns `403`). |
| Devices appear, then all go offline | Simulator stopped publishing, or `DEVICE_ONLINE_THRESHOLD` is shorter than `SIM_PUBLISH_INTERVAL`. Keep the threshold ≥ 3× the interval. |
| You see telemetry you did not publish | `MQTT_NAMESPACE` collides with someone else's on the public broker. Pick a unique one. |
| `health` reports `"mqtt": "disconnected"` | Broker unreachable. The API keeps serving history; paho retries with backoff and resubscribes on reconnect. |
| Backend exits with `DATABASE_URL is required` | `.env` not loaded or the variable not exported. |
| `address already in use` | Another instance is bound to `HTTP_ADDR`. |
| Compose fails with `Bind for 0.0.0.0:8080 failed: port is already allocated` | Something else on the host owns that port. Override `BACKEND_PORT`, `FRONTEND_PORT` or `POSTGRES_PORT` in `.env`. If you move the backend port you must also update `VITE_API_BASE_URL` (and rebuild the frontend) and add the new dashboard origin to `CORS_ALLOWED_ORIGINS`. |
| Frontend calls the wrong API host | `VITE_API_BASE_URL` is baked in at build time — rebuild the image/bundle after changing it. |
| Map tiles blank | OpenStreetMap tiles need outbound internet from the browser. |

## 14. Known limitations

- **At-least-once, not exactly-once.** QoS 1 can redeliver; duplicates are
  suppressed by the unique `(device_id, recorded_at)` index, so the second
  arrival is stored once and broadcast once.
- **Live events are best-effort.** If the hub queue or a client buffer is full,
  the event is dropped (and counted in `/health`) rather than slowing
  persistence. The dashboard recovers on its next poll or refetch.
- **Single-process hub.** Horizontal scaling would need a shared fan-out layer
  (Redis pub/sub, NATS) because each replica only knows its own clients.
- **No retention policy.** The telemetry table grows without bound; production
  would want partitioning or a TimescaleDB hypertable plus a drop policy.
- **No authentication.** The API and WebSocket are open; CORS and origin checks
  are the only gate. A deliberate scope decision for this build, not a
  production posture.
- **Device metadata is telemetry-derived.** There is no provisioning API, so a
  device exists once it has published once.
- **Frontend config is build-time.** Changing the API origin requires a rebuild.
- **The public broker is shared.** Namespace isolation is a convention, not a
  security boundary; anyone can publish into your namespace.

## 15. Design decisions and trade-offs

**Validate, persist, then broadcast.** The dashboard must never show a reading
the database rejected or lost, so the broadcast happens after a successful
commit. The cost is a few milliseconds of latency per event.

**Two Go modules, not one.** `simulator/` and `backend/` are separate modules so
the simulator stays genuinely standalone and carries no database or HTTP
dependencies. The duplicated payload struct (about 15 lines) is the price; a
shared module would have coupled the two deliverables.

**The MQTT callback only enqueues.** Database work inside paho's callback would
stall the broker connection and risk keepalive timeouts. A bounded channel plus
a worker pool decouples the two, and a full queue drops with a counter instead
of applying backpressure to the broker.

**Resubscribe from `OnConnect`.** Covers the first connect and every reconnect
with one code path, which removes the classic "connected but silently
unsubscribed" failure after a broker restart.

**Bounded first connect.** With `ConnectRetry` enabled, paho's connect token
stays pending while it retries, so a bounded wait is used: an unreachable broker
degrades the service (history still served, `/health` reports `degraded`) rather
than blocking startup forever.

**Hub state owned by one goroutine.** Registration, removal and broadcast all
flow through channels into a single loop, so the client set needs no mutex and
there is exactly one writer goroutine per connection — the contract
`gorilla/websocket` requires.

**Retry on deadlock.** Concurrent ingestion of the same device can deadlock
inside PostgreSQL, because the device upsert speculatively inserts against two
unique indexes. That is transient, so `Insert` retries the whole transaction up
to four times with a growing backoff and only surfaces an error if it keeps
failing. CI on Linux found this; a Mac never reproduced it.

**Guarded device upsert.** `WHERE devices.last_seen_at < EXCLUDED.last_seen_at`
means an out-of-order reading is still stored in the time series but cannot
regress the device's current state.

**Reverse-then-limit history.** Charts want ascending data, but a `LIMIT` on an
ascending scan returns the *oldest* rows. The query scans descending and the
page is reversed in Go, so a truncated page is still the most recent data.

**Client-side status recomputation.** The frontend recomputes online/offline
from `last_seen_at` on a 5 s tick, so a device that goes quiet ages out
immediately instead of waiting for the next fleet refetch.

**Live events patch the query cache.** A `telemetry.update` event mutates the
cached fleet and the open history window in place (dedup, in-order insert,
trim). Refetching an hour of history on every reading would be the obvious
wrong answer.

**Resync on reconnect.** Anything ingested while a client's socket was down was
never broadcast to it, so the provider invalidates the fleet and history queries
on a *re*-connect (not the first connect) and lets REST fill the gap.

**One WebSocket for the app.** The socket lives in a provider at the root;
components consume cache updates. No component opens its own connection.

**Lazy-loaded charts.** Recharts is the largest dependency and is only needed
once a device is selected, so the detail panel is a lazy chunk.

**Tailwind with a small token set.** Colours, shadows and spacing come from a
narrow theme extension rather than ad-hoc utility soup, which keeps the
industrial look consistent without a component library.
