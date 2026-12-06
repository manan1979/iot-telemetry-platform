# IoT Telemetry & Live Monitoring Platform — Assessment Submission

**Candidate:** Manan Saini
**Repository:** https://github.com/manan1979/iot-telemetry-platform (public, `main`)
**CI:** GitHub Actions, green on every push — Go race tests against a real PostgreSQL service, frontend typecheck/tests/build, and all three container images built.

---

## 1. What was built

An end-to-end IoT telemetry pipeline in three independently runnable deliverables:

| Deliverable | Stack | Runs standalone |
| --- | --- | --- |
| `simulator/` | Go, Paho MQTT | Yes — needs only a broker |
| `backend/` | Go, chi, pgx, gorilla/websocket | Yes — needs PostgreSQL + a broker |
| `frontend/` | React 18, TypeScript, Vite, Tailwind, Leaflet, Recharts, TanStack Query | Yes — needs the backend |

Data flow: simulated devices publish over MQTT → the backend validates and persists each reading in PostgreSQL → only after a successful commit is it broadcast over WebSocket → the React dashboard updates the map, cards and charts live. Historical queries go dashboard → REST → indexed PostgreSQL range scan.

## 2. Running it

```bash
git clone https://github.com/manan1979/iot-telemetry-platform.git
cd iot-telemetry-platform
cp .env.example .env          # set MQTT_NAMESPACE to something unique
docker compose up --build     # or: make up
```

Dashboard http://localhost:3000 · API http://localhost:8080/api/v1/health

The simulator can also be run on its own against the public broker — see README §7. `make help` lists shortcuts (`make up`, `make test`, `make smoke`, `make logs`).

## 3. Requirement coverage

**Simulator** — 1–5 concurrent devices (default 3, hard maximum 5), one goroutine each, fixed random GPS per device inside a configurable bounding box, publishes every 5 s over MQTT QoS 1, smooth bounded random walk for temperature and humidity (no jumps, reflects off range limits), context-based graceful shutdown with no goroutine leaks, survives broker outages and publish failures.

**Backend** — namespace-scoped wildcard subscription; the MQTT callback only copies the payload into a bounded queue so a slow database can never stall the broker connection; a worker pool validates, persists and broadcasts. Full validation (required fields, ranges, RFC3339 timestamps, GPS bounds, and the topic device id matched against the payload device id). Transactional device upsert plus telemetry insert, with a unique `(device_id, recorded_at)` index giving idempotency against QoS 1 redelivery. REST API with consistent envelopes, parameter validation, pagination and a rolling one-hour default window. WebSocket hub with heartbeats, per-client buffers and slow-consumer eviction. Embedded SQL migrations applied under a PostgreSQL advisory lock. Ordered graceful shutdown.

**Dashboard** — sidebar and top bar, summary cards (total / online / offline / average temperature / average humidity), interactive Leaflet map with per-device markers and live temperature-humidity bubbles, device list, and a detail panel with last-hour temperature and humidity charts. One WebSocket for the whole app; live events are merged into the existing query caches (dedupe, in-order insert, bounded retention) rather than refetching history. Loading skeletons, empty states, error states with retry, connection indicator, responsive layout.

**Infrastructure** — multi-stage non-root images (simulator 23 MB, backend 35 MB, frontend 83 MB), Docker Compose with a PostgreSQL health check gating backend startup, persistent volume, restart policies, fully environment-driven configuration, public EMQX broker by default (no local broker required).

**Testing** — 88 Go test functions (plus 77 table cases) and 45 frontend tests. Go suites run under `-race`; the repository and full-pipeline suites run against a real PostgreSQL instance.

**Documentation** — `README.md` (architecture diagram, configuration reference, API and WebSocket docs, schema and indexing rationale, troubleshooting, limitations, design trade-offs) and `INTERVIEW_GUIDE.md` (architecture walkthrough plus 29 questions and answers, all tied to code that exists).

## 4. Verification performed

- **Against the live public broker** (`broker.emqx.io`): 104 messages ingested with zero dropped; REST returning the live fleet; WebSocket clients receiving `telemetry.update` frames; six deliberately malformed publishes rejected (bad JSON, topic/payload device-id mismatch, out-of-range temperature, invalid latitude, bad timestamp, missing field); a duplicate suppressed; a foreign namespace ignored; clean `SIGTERM` shutdown of both processes.
- **Under Docker Compose**: all four containers healthy; verified in a browser — live map, summary cards, device selection opening both hour-long charts, with chart points growing purely from WebSocket events. Over three minutes of streaming the dashboard issued exactly one `/devices` and one `/telemetry` request. A `docker compose restart backend` was survived: the dashboard reconnected on its own and resynced over REST.
- **In CI**: Linux CI found two issues a single developer machine never reproduced — a PostgreSQL deadlock under concurrent inserts for the same device (now classified by SQLSTATE and retried), and two test binaries sharing one database because `go test` parallelises packages (each DB-backed suite now migrates a private schema). Both are written up in `INTERVIEW_GUIDE.md` §28.

## 5. Notable engineering decisions

- **Validate → persist → broadcast, in that order.** The dashboard never shows a reading the database does not hold.
- **The MQTT callback never blocks.** Bounded queue plus worker pool; overflow is dropped and counted rather than applying backpressure to the broker.
- **Resubscribe from `OnConnect`.** Removes the "connected but silently unsubscribed" failure after a broker restart.
- **No duplicate `(device_id, recorded_at DESC)` index.** A b-tree is walked backwards at the same cost, so the unique index already serves the history query; a second index would only add write cost on the hot path.
- **History is scanned newest-first and reversed.** A `LIMIT` on an ascending scan would return the oldest rows, which is the opposite of what a live chart needs.
- **Live events patch the client cache.** Refetching an hour of history per reading would be the obvious wrong answer.

Known limitations (at-least-once delivery, best-effort live events, single-process hub, no retention policy, no authentication) are listed with reasoning in README §14.

---

*Full technical detail: `README.md`. Interview preparation material: `INTERVIEW_GUIDE.md`.*
