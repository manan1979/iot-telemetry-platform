package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/httpapi/handlers"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/httpapi/middleware"
)

type Dependencies struct {
	Devices        *handlers.Devices
	Health         *handlers.Health
	WebSocket      http.Handler
	AllowedOrigins []string
	Logger         *slog.Logger
}

func NewRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(middleware.Recoverer(deps.Logger))
	r.Use(middleware.RequestLogger(deps.Logger))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   deps.AllowedOrigins,
		AllowedMethods:   []string{http.MethodGet, http.MethodOptions},
		AllowedHeaders:   []string{"Accept", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           int((5 * time.Minute).Seconds()),
	}))

	r.Route("/api/v1", func(r chi.Router) {
		r.Method(http.MethodGet, "/health", deps.Health)
		// Container probes and load balancers commonly send HEAD; chi does not
		// derive it from the GET route.
		r.Method(http.MethodHead, "/health", deps.Health)
		r.Method(http.MethodGet, "/ws", deps.WebSocket)

		r.Route("/devices", func(r chi.Router) {
			r.Get("/", deps.Devices.List)
			r.Get("/{deviceID}", deps.Devices.Get)
			r.Get("/{deviceID}/telemetry", deps.Devices.History)
			r.Get("/{deviceID}/telemetry/latest", deps.Devices.LatestForDevice)
		})

		r.Get("/telemetry/latest", deps.Devices.LatestForAllDevices)
	})

	r.NotFound(jsonStatus(http.StatusNotFound, "not_found", "no such endpoint"))
	r.MethodNotAllowed(jsonStatus(http.StatusMethodNotAllowed, "method_not_allowed", "method is not supported for this endpoint"))

	return r
}

func jsonStatus(status int, code, message string) http.HandlerFunc {
	body := fmt.Sprintf(`{"error":{"code":%q,"message":%q}}`, code, message)

	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}
