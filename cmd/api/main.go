package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/database"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/tracker"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HealthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

type APIServer struct {
	pool    *pgxpool.Pool
	queries *generateddb.Queries
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}

	defer pool.Close()

	api := &APIServer{
		pool:    pool,
		queries: generateddb.New(pool),
	}

	authService := auth.NewService(api.queries)
	sessionService := auth.NewSessionService(api.queries)
	accessTokenService := auth.NewAccessTokenService(api.queries)
	secureCookies := os.Getenv("COOKIE_SECURE") == "true"

	authHandler := auth.NewHandler(
		authService,
		sessionService,
		accessTokenService,
		secureCookies,
	)
	store := tracker.NewStore(api.queries)
	applicationService := tracker.NewApplicationService(store)
	taskService := tracker.NewTaskService(store)
	activityService := tracker.NewActivityService(store)

	trackerHandler := tracker.NewHandler(
		applicationService,
		taskService,
		activityService,
	)
	reminderService := tracker.NewReminderService(store)
	reminderHandler := tracker.NewReminderHandler(reminderService)

	router := newRouter(
		api,
		authHandler,
		sessionService,
		accessTokenService,
		trackerHandler,
		reminderHandler,
	)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("API server starting", "address", server.Addr)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
