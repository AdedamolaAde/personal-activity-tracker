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

	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/database"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/idempotency"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/observability"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/ratelimit"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/tracker"
	"github.com/jackc/pgx/v5/pgxpool"
)

type APIServer struct {
	pool    *pgxpool.Pool
	queries *generateddb.Queries
	logger  *slog.Logger
	metrics *observability.Metrics
	ready   observability.ReadinessCheck
}

func main() {
	logger := observability.NewLogger(os.Stdout, os.Getenv("LOG_LEVEL"))

	runCtx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := database.NewPool(startupCtx)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}

	defer pool.Close()

	metrics := observability.NewMetrics()

	api := &APIServer{
		pool:    pool,
		queries: generateddb.New(pool),
		logger:  logger,
		metrics: metrics,
		ready: func(ctx context.Context) error {
			return database.CheckReady(ctx, pool)
		},
	}

	authService := auth.NewService(
		api.queries,
		auth.WithRegistrationEnabled(os.Getenv("REGISTRATION_ENABLED") != "false"),
	)
	sessionService := auth.NewSessionService(api.queries)
	accessTokenService := auth.NewAccessTokenService(api.queries)
	secureCookies := os.Getenv("COOKIE_SECURE") == "true"
	// Email delivery stays off until an email provider is configured. The
	// setting gates both automatic and manually scheduled email reminders.
	emailDeliveryEnabled := os.Getenv("EMAIL_DELIVERY_ENABLED") == "true"

	// Login rate limiting: default 5 attempts per minute per client IP.
	loginMaxAttempts := 5
	if v := os.Getenv("RATE_LIMIT_LOGIN_MAX_ATTEMPTS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			loginMaxAttempts = n
		}
	}
	loginWindow := time.Minute
	if v := os.Getenv("RATE_LIMIT_LOGIN_WINDOW"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			loginWindow = d
		}
	}
	loginLimiter := ratelimit.NewLimiter(loginMaxAttempts, loginWindow)

	authHandler := auth.NewHandler(
		authService,
		sessionService,
		accessTokenService,
		secureCookies,
	)
	store := tracker.NewStore(api.queries)

	idempotencyService := idempotency.NewService(store)

	applicationService := tracker.NewApplicationService(
		store,
		tracker.WithEmailDeliveryEnabled(emailDeliveryEnabled),
		tracker.WithCompanyLookup(store),
	)
	taskService := tracker.NewTaskService(
		store,
		tracker.WithEmailDeliveryEnabled(emailDeliveryEnabled),
	)
	activityService := tracker.NewActivityService(store)
	readModelService := tracker.NewReadModelService(store)

	insightsService := tracker.NewInsightsService(store)

	trackerHandler := tracker.NewHandler(
		applicationService,
		taskService,
		activityService,
		readModelService,
	)
	trackerHandler.WithInsights(insightsService)

	projectService := tracker.NewProjectService(store)
	projectHandler := tracker.NewProjectHandler(projectService)

	companyService := tracker.NewCompanyService(store)
	companyHandler := tracker.NewCompanyHandler(companyService)

	reminderService := tracker.NewReminderService(
		store,
		tracker.WithEmailDeliveryEnabled(emailDeliveryEnabled),
	)
	reminderHandler := tracker.NewReminderHandler(reminderService)

	router := newRouter(
		api,
		authHandler,
		sessionService,
		accessTokenService,
		trackerHandler,
		reminderHandler,
		projectHandler,
		companyHandler,
		idempotencyService,
		loginLimiter,
	)

	server := &http.Server{
		Addr:              apiListenAddress(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	logger.Info("API server starting", "address", server.Addr)

	if err := observability.RunServer(
		runCtx,
		logger,
		server,
		15*time.Second,
	); err != nil {
		logger.Error("API server stopped with error", "error", err)
		os.Exit(1)
	}

	logger.Info("API server stopped")
}

func apiListenAddress() string {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return ":" + port
}

// refreshReminderQueueMetrics keeps the database-derived gauges current even
// when no worker traffic is flowing through this process.
func refreshReminderQueueMetrics(
	ctx context.Context,
	logger *slog.Logger,
	reminders *tracker.ReminderService,
	metrics *observability.Metrics,
) {
	refresh := func() {
		statsCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()

		stats, err := reminders.QueueStats(statsCtx)
		if err != nil {
			logger.Warn("reminder queue metrics refresh failed", "error", err)
			return
		}

		metrics.SetReminderQueueStats(
			stats.Pending,
			stats.Processing,
			stats.OldestDueAge,
		)
	}

	refresh()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refresh()
		}
	}
}
