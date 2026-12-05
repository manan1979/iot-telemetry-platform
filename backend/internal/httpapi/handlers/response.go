package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

type envelope struct {
	Data any `json:"data"`
}

type errorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, logger *slog.Logger, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		logger.Error("write json response", "error", err)
	}
}

func writeData(w http.ResponseWriter, logger *slog.Logger, status int, data any) {
	writeJSON(w, logger, status, envelope{Data: data})
}

func writeError(w http.ResponseWriter, logger *slog.Logger, status int, code, message string) {
	writeJSON(w, logger, status, errorBody{Error: apiError{Code: code, Message: message}})
}

// writeServiceError maps domain errors onto status codes in one place so every
// handler reports the same way.
func writeServiceError(w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, domain.ErrDeviceNotFound):
		writeError(w, logger, http.StatusNotFound, "device_not_found", err.Error())
	case errors.Is(err, domain.ErrInvalidRange):
		writeError(w, logger, http.StatusBadRequest, "invalid_range", err.Error())
	default:
		logger.Error("unhandled service error", "error", err)
		writeError(w, logger, http.StatusInternalServerError, "internal_error", "unexpected server error")
	}
}
