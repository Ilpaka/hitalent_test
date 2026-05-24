// Command api — HTTP-сервис подразделений/сотрудников.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ilpaka/hitalent/internal/config"
	"github.com/ilpaka/hitalent/internal/repository"
	"github.com/ilpaka/hitalent/internal/service"
	"github.com/ilpaka/hitalent/internal/transport/httpx"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", slog.String("err", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	logger.Info("starting service",
		slog.String("addr", cfg.HTTPAddr),
		slog.String("log_level", cfg.LogLevel),
		slog.Duration("shutdown_timeout", cfg.ShutdownTimeout),
	)

	db, err := openDB(cfg.DBDsn, cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer closeDB(db, logger)

	// Wiring: repo → service → transport.
	deptRepo := repository.NewDepartmentRepository(db)
	empRepo := repository.NewEmployeeRepository(db)
	txMgr := repository.NewTxManager(db)

	deptSvc := service.NewDepartmentService(deptRepo, empRepo, txMgr, logger)
	empSvc := service.NewEmployeeService(deptRepo, empRepo, logger)

	router := httpx.NewRouter(httpx.Deps{
		DB:         db,
		DeptSvc:    deptSvc,
		EmployeSvc: empSvc,
		Logger:     logger,
	})

	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: router,
		// ReadHeaderTimeout защищает от Slowloris-атак.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Контекст, отменяющийся на SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", slog.String("addr", cfg.HTTPAddr))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil {
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	logger.Info("service stopped")
	return nil
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}

// openDB подключается к PostgreSQL через GORM.
// LogLevel приложения мапится на GORM logger: debug → Info (видим все SQL),
// иначе Warn (видим только медленные и ошибки).
func openDB(dsn, appLogLevel string) (*gorm.DB, error) {
	gormLvl := gormlogger.Warn
	if strings.ToLower(appLogLevel) == "debug" {
		gormLvl = gormlogger.Info
	}
	return gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormLvl),
	})
}

func closeDB(db *gorm.DB, logger *slog.Logger) {
	sqlDB, err := db.DB()
	if err != nil {
		logger.Warn("cannot get *sql.DB for close", slog.String("err", err.Error()))
		return
	}
	if err := sqlDB.Close(); err != nil {
		logger.Warn("db close failed", slog.String("err", err.Error()))
	}
}
