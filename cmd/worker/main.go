package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/database"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/email"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/idempotency"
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

	store := tracker.NewStore(generateddb.New(pool))

	idempotencyService := idempotency.NewService(store)

	reminderService := tracker.NewReminderService(store)

	// Build the reminder deliverer. In-app reminders are always available;
	// email reminders are enabled when SMTP_HOST is configured.
	deliverer := buildReminderDeliverer(logger, store)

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

	// Idempotency key cleanup: delete keys older than the TTL every hour.
	cleanupInterval := time.Hour
	if v := os.Getenv("IDEMPOTENCY_CLEANUP_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cleanupInterval = d
		}
	}
	cleanupTTL := idempotency.DefaultIdempotencyKeyTTL
	if v := os.Getenv("IDEMPOTENCY_KEY_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cleanupTTL = d
		}
	}

	go func() {
		cleanupTicker := time.NewTicker(cleanupInterval)
		defer cleanupTicker.Stop()

		// Run once immediately.
		runIdempotencyCleanup(ctx, logger, idempotencyService, cleanupTTL)

		for {
			select {
			case <-ctx.Done():
				return
			case <-cleanupTicker.C:
				runIdempotencyCleanup(ctx, logger, idempotencyService, cleanupTTL)
			}
		}
	}()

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
		"email_delivery", emailDeliveryConfigured(),
	)

	worker.Run(ctx)

	if err := <-serverErrors; err != nil {
		logger.Error("worker metrics server stopped with error", "error", err)
		os.Exit(1)
	}

	logger.Info("reminder worker stopped")
}

// buildReminderDeliverer returns a deliverer that handles in-app reminders
// and, when SMTP is configured, email reminders.
func buildReminderDeliverer(
	logger *slog.Logger,
	store *tracker.Store,
) tracker.ReminderDeliverer {
	inApp := tracker.NewInAppReminderDeliverer(logger)

	smtpHost := os.Getenv("SMTP_HOST")
	if smtpHost == "" {
		logger.Info(
			"email delivery not configured; SMTP_HOST not set",
		)
		return inApp
	}

	smtpPort := 25
	if v := os.Getenv("SMTP_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			smtpPort = n
		}
	}

	provider := email.NewSMTPProvider(
		smtpHost,
		smtpPort,
		os.Getenv("SMTP_USERNAME"),
		os.Getenv("SMTP_PASSWORD"),
		os.Getenv("SMTP_FROM"),
	)

	emailDeliverer := tracker.NewEmailReminderDeliverer(
		provider,
		os.Getenv("SMTP_FROM"),
		store,
		logger,
	)

	logger.Info(
		"email delivery configured",
		"smtp_host", smtpHost,
		"smtp_port", smtpPort,
		"from", os.Getenv("SMTP_FROM"),
	)

	return tracker.NewChannelDeliverer(inApp, emailDeliverer)
}

// emailDeliveryConfigured reports whether SMTP_HOST is set.
func emailDeliveryConfigured() bool {
	return os.Getenv("SMTP_HOST") != ""
}

// runIdempotencyCleanup deletes idempotency keys older than the TTL and logs
// the result.
func runIdempotencyCleanup(
	ctx context.Context,
	logger *slog.Logger,
	svc *idempotency.Service,
	ttl time.Duration,
) {
	cutoff := time.Now().Add(-ttl)
	if err := svc.CleanupExpired(ctx, cutoff); err != nil {
		logger.Error("idempotency cleanup failed", "error", err)
		return
	}

	logger.Info("idempotency cleanup complete", "ttl", ttl.String())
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
