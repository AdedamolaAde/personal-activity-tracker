package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/database"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/observability"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/tracker"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger(os.Stdout, os.Getenv("LOG_LEVEL"))

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	startupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := database.NewPool(startupCtx)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	metrics := observability.NewMetrics()

	reminderService := tracker.NewReminderService(tracker.NewStore(generateddb.New(pool)))
	deliverer := tracker.NewInAppReminderDeliverer(logger)

	worker := tracker.NewReminderWorker(
		reminderService,
		deliverer,
		logger,
		tracker.ReminderWorkerConfig{
			BatchSize:    50,
			PollInterval: 15 * time.Second,
			Metrics:      metrics,
		},
	)

	metricsAddr := os.Getenv("WORKER_METRICS_ADDR")
	if metricsAddr == "" {
		metricsAddr = ":9091"
	}

	metricsServer := newMetricsServer(metricsAddr, pool, metrics, logger)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- observability.RunServer(
			ctx,
			logger,
			metricsServer,
			10*time.Second,
		)
	}()

	logger.Info(
		"reminder worker starting",
		"metrics_address", metricsAddr,
	)

	worker.Run(ctx)

	if err := <-serverErrors; err != nil {
		logger.Error("worker metrics server stopped with error", "error", err)
		os.Exit(1)
	}

	logger.Info("reminder worker stopped")
}

func newMetricsServer(
	address string,
	pool *pgxpool.Pool,
	metrics *observability.Metrics,
	logger *slog.Logger,
) *http.Server {
	healthHandler := observability.NewHealthHandler(
		func(ctx context.Context) error {
			return database.CheckReady(ctx, pool)
		},
		logger,
	)

	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	mux.HandleFunc("/health/live", healthHandler.Live)
	mux.HandleFunc("/health/ready", healthHandler.Ready)

	return &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
}
