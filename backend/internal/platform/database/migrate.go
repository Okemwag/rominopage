package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for goose
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// MigrateUp applies River's schema first and then the application migrations,
// so application migrations may grant privileges on River tables. It must run
// with the migration role, never the runtime application role.
func MigrateUp(ctx context.Context, databaseURL string, migrations fs.FS) error {
	pool, err := Open(ctx, databaseURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("create river migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river migrations: %w", err)
	}
	return withGoose(databaseURL, migrations, func(p *goose.Provider) error {
		_, err := p.Up(ctx)
		return err
	})
}

// MigrateDownAll reverts every application migration. It is for disposable
// test databases only; production uses forward migrations.
func MigrateDownAll(ctx context.Context, databaseURL string, migrations fs.FS) error {
	return withGoose(databaseURL, migrations, func(p *goose.Provider) error {
		_, err := p.DownTo(ctx, 0)
		return err
	})
}

// MigrationStatus returns one line per application migration.
func MigrationStatus(ctx context.Context, databaseURL string, migrations fs.FS) ([]string, error) {
	var lines []string
	err := withGoose(databaseURL, migrations, func(p *goose.Provider) error {
		results, err := p.Status(ctx)
		if err != nil {
			return err
		}
		for _, r := range results {
			lines = append(lines, fmt.Sprintf("%-8s %s", r.State, r.Source.Path))
		}
		return nil
	})
	return lines, err
}

func withGoose(databaseURL string, migrations fs.FS, fn func(*goose.Provider) error) error {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}
	return fn(provider)
}
