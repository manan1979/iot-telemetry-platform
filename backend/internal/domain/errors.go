package domain

import "errors"

var (
	ErrDeviceNotFound  = errors.New("device not found")
	ErrDuplicateRecord = errors.New("telemetry record already exists")
	ErrInvalidRange    = errors.New("invalid time range")
)
