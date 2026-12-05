package handlers

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/service"
)

type DeviceService interface {
	Fleet(ctx context.Context) (service.Fleet, error)
	Get(ctx context.Context, deviceID string) (domain.DeviceView, error)
	History(ctx context.Context, req service.HistoryRequest) (service.History, error)
	LatestForDevice(ctx context.Context, deviceID string) (domain.Telemetry, error)
	LatestForAllDevices(ctx context.Context) ([]domain.Telemetry, error)
}

type Devices struct {
	service DeviceService
	logger  *slog.Logger
}

func NewDevices(service DeviceService, logger *slog.Logger) *Devices {
	return &Devices{service: service, logger: logger}
}

func (h *Devices) List(w http.ResponseWriter, r *http.Request) {
	fleet, err := h.service.Fleet(r.Context())
	if err != nil {
		writeServiceError(w, h.logger, err)
		return
	}
	writeData(w, h.logger, http.StatusOK, fleet)
}

func (h *Devices) Get(w http.ResponseWriter, r *http.Request) {
	deviceID, err := parseDeviceID(chi.URLParam(r, "deviceID"))
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_device_id", err.Error())
		return
	}

	device, err := h.service.Get(r.Context(), deviceID)
	if err != nil {
		writeServiceError(w, h.logger, err)
		return
	}
	writeData(w, h.logger, http.StatusOK, device)
}

func (h *Devices) History(w http.ResponseWriter, r *http.Request) {
	deviceID, err := parseDeviceID(chi.URLParam(r, "deviceID"))
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_device_id", err.Error())
		return
	}

	from, err := parseTimeParam(r, "from")
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_query_parameter", err.Error())
		return
	}
	to, err := parseTimeParam(r, "to")
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_query_parameter", err.Error())
		return
	}
	limit, err := parseIntParam(r, "limit")
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_query_parameter", err.Error())
		return
	}
	offset, err := parseIntParam(r, "offset")
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_query_parameter", err.Error())
		return
	}

	history, err := h.service.History(r.Context(), service.HistoryRequest{
		DeviceID: deviceID,
		From:     from,
		To:       to,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		writeServiceError(w, h.logger, err)
		return
	}

	writeData(w, h.logger, http.StatusOK, history)
}

func (h *Devices) LatestForDevice(w http.ResponseWriter, r *http.Request) {
	deviceID, err := parseDeviceID(chi.URLParam(r, "deviceID"))
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_device_id", err.Error())
		return
	}

	reading, err := h.service.LatestForDevice(r.Context(), deviceID)
	if err != nil {
		writeServiceError(w, h.logger, err)
		return
	}
	writeData(w, h.logger, http.StatusOK, reading)
}

func (h *Devices) LatestForAllDevices(w http.ResponseWriter, r *http.Request) {
	readings, err := h.service.LatestForAllDevices(r.Context())
	if err != nil {
		writeServiceError(w, h.logger, err)
		return
	}
	writeData(w, h.logger, http.StatusOK, readings)
}
