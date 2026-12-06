package repository

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsRetryable(t *testing.T) {
	tests := map[string]struct {
		err  error
		want bool
	}{
		"deadlock":              {&pgconn.PgError{Code: pgerrcode.DeadlockDetected}, true},
		"serialization failure": {&pgconn.PgError{Code: pgerrcode.SerializationFailure}, true},
		"wrapped deadlock":      {fmt.Errorf("upsert device: %w", &pgconn.PgError{Code: pgerrcode.DeadlockDetected}), true},
		"unique violation":      {&pgconn.PgError{Code: pgerrcode.UniqueViolation}, false},
		"undefined table":       {&pgconn.PgError{Code: pgerrcode.UndefinedTable}, false},
		"plain error":           {errors.New("connection refused"), false},
		"nil":                   {nil, false},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := isRetryable(tt.err); got != tt.want {
				t.Errorf("isRetryable(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestRetryBackoffGrows(t *testing.T) {
	if retryBackoff(1) >= retryBackoff(2) {
		t.Errorf("backoff did not grow: %s then %s", retryBackoff(1), retryBackoff(2))
	}
}
