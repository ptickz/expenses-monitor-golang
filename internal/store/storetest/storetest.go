// Package storetest connects tests to the test database from TEST_DB_DSN.
package storetest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// Pool returns a pool to an emptied test database: every table except
// currencies is truncated and all currencies are inactive.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	loadEnv(t)
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN is not set")
	}
	if dsn == os.Getenv("DB_DSN") {
		t.Fatal("TEST_DB_DSN must not point to the dev database")
	}

	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	reset(t, pool)

	return pool
}

func loadEnv(t *testing.T) {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			_ = godotenv.Load(filepath.Join(dir, ".env"))
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

func reset(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	_, err := pool.Exec(t.Context(), `
		DO $$
		DECLARE
			tables text;
		BEGIN
			SELECT string_agg(quote_ident(tablename), ', ') INTO tables
			FROM pg_tables
			WHERE schemaname = 'public' AND tablename NOT IN ('goose_db_version', 'currencies');
			EXECUTE 'TRUNCATE ' || tables || ' RESTART IDENTITY CASCADE';
		END $$;
		UPDATE currencies SET active = false;
	`)
	if err != nil {
		t.Fatalf("reset db: %v", err)
	}
}
