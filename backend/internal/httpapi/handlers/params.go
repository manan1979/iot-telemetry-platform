package handlers

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var deviceIDParam = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)

func parseDeviceID(raw string) (string, error) {
	deviceID := strings.ToLower(strings.TrimSpace(raw))
	if !deviceIDParam.MatchString(deviceID) {
		return "", fmt.Errorf("device id %q is not a valid identifier", raw)
	}
	return deviceID, nil
}

func parseTimeParam(r *http.Request, name string) (*time.Time, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, nil
	}

	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("%s=%q must be an RFC3339 timestamp", name, raw)
	}

	utc := parsed.UTC()
	return &utc, nil
}

func parseIntParam(r *http.Request, name string) (*int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return nil, fmt.Errorf("%s=%q must be an integer", name, raw)
	}
	return &value, nil
}
