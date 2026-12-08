package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/database"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/tracker"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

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

	reminderService := tracker.NewReminderService(tracker.NewStore(generateddb.New(pool)))
	deliverer := tracker.NewInAppReminderDeliverer(logger)

	worker := tracker.NewReminderWorker(
		reminderService,
		deliverer,
		logger,
		tracker.ReminderWorkerConfig{
			BatchSize:    50,
			PollInterval: 15 * time.Second,
		},
	)

	logger.Info("reminder worker starting")

	worker.Run(ctx)

	logger.Info("reminder worker stopped")
}
