package seed

import (
	"context"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Run executes the SQL seed file (idempotent INSERTs). Path defaults to scripts/seed.sql.
func Run(ctx context.Context, pool *pgxpool.Pool, path string) error {
	if path == "" {
		path = "scripts/seed.sql"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, string(b))
	return err
}
