// Package testsupport wires tests to a real PostgreSQL instance.
package testsupport

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	backend "github.com/manan1979/iot-telemetry-platform/backend"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/database"
)

// OpenPool connects to TEST_DATABASE_URL and migrates a schema reserved for one
// test binary. `go test` runs packages in parallel against the same database,
// so without a private schema two suites would truncate each other's rows.
// Returns a nil pool when TEST_DATABASE_URL is unset, which lets the caller
// skip instead of failing.
func OpenPool(ctx context.Context, schema string) (*pgxpool.Pool, error) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		return nil, nil
	}

	if err := createSchema(ctx, url, schema); err != nil {
		return nil, err
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 6
	cfg.MinConns = 1
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create test pool: %w", err)
	}

	if err := database.Migrate(ctx, pool, backend.Migrations, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate schema %s: %w", schema, err)
	}

	return pool, nil
}

func createSchema(ctx context.Context, url, schema string) error {
	setupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	setup, err := database.Connect(setupCtx, database.PoolConfig{
		URL:            url,
		MaxConns:       1,
		MinConns:       1,
		ConnectTimeout: 20 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("connect to test database: %w", err)
	}
	defer setup.Close()

	// Dropping first keeps a run independent of whatever a previous run left.
	if _, err := setup.Exec(setupCtx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", quoteIdentifier(schema))); err != nil {
		return fmt.Errorf("drop schema %s: %w", schema, err)
	}
	if _, err := setup.Exec(setupCtx, fmt.Sprintf("CREATE SCHEMA %s", quoteIdentifier(schema))); err != nil {
		return fmt.Errorf("create schema %s: %w", schema, err)
	}

	return nil
}

// quoteIdentifier is only ever given a constant from a test, but schema names
// are interpolated rather than parameterised, so they are quoted anyway.
func quoteIdentifier(name string) string {
	quoted := make([]rune, 0, len(name)+2)
	quoted = append(quoted, '"')
	for _, r := range name {
		if r == '"' {
			quoted = append(quoted, '"')
		}
		quoted = append(quoted, r)
	}
	return string(append(quoted, '"'))
}
