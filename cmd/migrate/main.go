// Бинарь для goose-миграций. В docker-compose стартует отдельным контейнером
// до app через service_completed_successfully.
// Локально проще через `make migrate-up` (goose CLI).
package main

import (
	"database/sql"
	"log/slog"
	"os"

	"github.com/ilpaka/hitalent/internal/config"
	"github.com/ilpaka/hitalent/migrations"

	_ "github.com/jackc/pgx/v5/stdlib" // регистрирует драйвер "pgx" для database/sql
	"github.com/pressly/goose/v3"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", slog.String("err", err.Error()))
		os.Exit(1)
	}

	db, err := sql.Open("pgx", cfg.DBDsn)
	if err != nil {
		logger.Error("open db", slog.String("err", err.Error()))
		os.Exit(1)
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		logger.Error("goose dialect", slog.String("err", err.Error()))
		os.Exit(1)
	}

	logger.Info("running migrations")
	if err := goose.Up(db, "."); err != nil {
		logger.Error("migrations failed", slog.String("err", err.Error()))
		os.Exit(1)
	}
	logger.Info("migrations applied successfully")
}
