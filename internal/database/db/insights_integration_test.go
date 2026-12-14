package db_test

import (
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestInsightsQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	user := createDisposableUser(t, ctx, pool, queries, "insights-user")

	// Create applications in various statuses.
	statuses := []string{"saved", "saved", "preparing", "applied", "applied", "interview", "offer", "rejected"}
	for _, status := range statuses {
		_, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
			UserID:    user.ID,
			RoleTitle: "Role " + status,
			Status:    strPtr(status),
		})
		if err != nil {
			t.Fatalf("create application (%s): %v", status, err)
		}
	}

	// Funnel.
	funnel, err := queries.GetFunnel(ctx, user.ID)
	if err != nil {
		t.Fatalf("get funnel: %v", err)
	}
	counts := make(map[string]int64)
	for _, row := range funnel {
		counts[row.Status] = row.Count
	}
	if counts["applied"] != 2 || counts["saved"] != 2 || counts["rejected"] != 1 {
		t.Fatalf("unexpected funnel counts: %+v", funnel)
	}

	// Cross-user isolation: other user sees no applications.
	other := createDisposableUser(t, ctx, pool, queries, "insights-other")
	otherFunnel, err := queries.GetFunnel(ctx, other.ID)
	if err != nil {
		t.Fatalf("get funnel for other user: %v", err)
	}
	if len(otherFunnel) != 0 {
		t.Fatalf("expected empty funnel for other user, got %+v", otherFunnel)
	}

	// Create activities across multiple days for heatmap.
	baseDate := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	activityDays := []time.Time{
		baseDate,
		baseDate.Add(24 * time.Hour),
		baseDate.Add(24 * time.Hour),
		baseDate.Add(48 * time.Hour),
	}
	for _, occurredAt := range activityDays {
		_, err := queries.CreateActivity(ctx, generateddb.CreateActivityParams{
			UserID:          user.ID,
			Title:           "Activity",
			ActivityType:    strPtr("other"),
			OccurredAt:      pgtype.Timestamptz{Time: occurredAt, Valid: true},
			DurationMinutes: int32Ptr(30),
		})
		if err != nil {
			t.Fatalf("create activity: %v", err)
		}
	}

	// Heatmap.
	from := baseDate
	to := baseDate.Add(72 * time.Hour)
	heatmap, err := queries.GetHeatmap(ctx, generateddb.GetHeatmapParams{
		UserID:   user.ID,
		FromDate: pgtype.Timestamptz{Time: from, Valid: true},
		ToDate:   pgtype.Timestamptz{Time: to, Valid: true},
	})
	if err != nil {
		t.Fatalf("get heatmap: %v", err)
	}
	if len(heatmap) != 3 {
		t.Fatalf("expected 3 heatmap days, got %d: %+v", len(heatmap), heatmap)
	}
	totalCount := int64(0)
	for _, row := range heatmap {
		totalCount += row.ActivityCount
	}
	if totalCount != 4 {
		t.Fatalf("expected total activity count 4, got %d", totalCount)
	}

	// Create application and change status twice to generate status_changed events.
	app, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    user.ID,
		RoleTitle: "Stage Test",
		Status:    strPtr("saved"),
	})
	if err != nil {
		t.Fatalf("create application for stages: %v", err)
	}

	updated, err := queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		RoleTitle: app.RoleTitle,
		Status:    "applied",
		Priority:  app.Priority,
		Notes:     app.Notes,
		Tags:      app.Tags,
		Metadata:  app.Metadata,
		ID:        app.ID,
		UserID:    user.ID,
		Version:   app.Version,
	})
	if err != nil {
		t.Fatalf("update application to applied: %v", err)
	}

	_, err = queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		RoleTitle: updated.RoleTitle,
		Status:    "interview",
		Priority:  updated.Priority,
		Notes:     updated.Notes,
		Tags:      updated.Tags,
		Metadata:  updated.Metadata,
		ID:        updated.ID,
		UserID:    user.ID,
		Version:   updated.Version,
	})
	if err != nil {
		t.Fatalf("update application to interview: %v", err)
	}

	// Time in stage.
	timeInStage, err := queries.GetTimeInStage(ctx, user.ID)
	if err != nil {
		t.Fatalf("get time in stage: %v", err)
	}
	if len(timeInStage) != 1 {
		t.Fatalf("expected 1 time-in-stage entry, got %d", len(timeInStage))
	}
	if timeInStage[0].Status == nil || *timeInStage[0].Status != "applied" {
		t.Fatalf("expected status 'applied', got %v", timeInStage[0].Status)
	}
	if timeInStage[0].Transitions != 1 {
		t.Fatalf("expected 1 transition, got %d", timeInStage[0].Transitions)
	}

	// Streaks.
	streaks, err := queries.GetStreaks(ctx, user.ID)
	if err != nil {
		t.Fatalf("get streaks: %v", err)
	}
	if len(streaks) == 0 {
		t.Fatal("expected at least 1 streak")
	}
	if streaks[0].Length < 2 {
		t.Fatalf("expected streak length >= 2, got %d", streaks[0].Length)
	}
}
