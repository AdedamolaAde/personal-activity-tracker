package tracker

import (
	"context"
	"fmt"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

// InsightsRepository is the repository interface for insight queries.
// It is satisfied by *Store, which embeds the sqlc-generated Queries.
type InsightsRepository interface {
	GetFunnel(context.Context, pgtype.UUID) ([]generateddb.GetFunnelRow, error)
	GetHeatmap(context.Context, generateddb.GetHeatmapParams) ([]generateddb.GetHeatmapRow, error)
	GetTimeInStage(context.Context, pgtype.UUID) ([]generateddb.GetTimeInStageRow, error)
	GetStreaks(context.Context, pgtype.UUID) ([]generateddb.GetStreaksRow, error)
}

// InsightsService provides read-only analytical queries over a user's data.
type InsightsService struct {
	insights InsightsRepository
}

func NewInsightsService(repo InsightsRepository) *InsightsService {
	return &InsightsService{insights: repo}
}

// FunnelEntry is a single bucket in the application funnel: a status and its count.
type FunnelEntry struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

// FunnelResult is the distribution of non-archived applications by status.
type FunnelResult struct {
	Entries []FunnelEntry `json:"entries"`
	Total   int64         `json:"total"`
}

// HeatmapEntry is a single day's activity count.
type HeatmapEntry struct {
	Day           string `json:"day"`
	ActivityCount int64  `json:"activity_count"`
}

// HeatmapResult is the count of logged activities per day over a time range.
type HeatmapResult struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Entries []HeatmapEntry `json:"entries"`
}

// TimeInStageEntry is the average time spent in an application status before moving on.
type TimeInStageEntry struct {
	Status      string  `json:"status"`
	Transitions int64   `json:"transitions"`
	AvgDays     float64 `json:"avg_days"`
}

// TimeInStageResult is the average time in stage per application status.
type TimeInStageResult struct {
	Entries []TimeInStageEntry `json:"entries"`
}

// StreakEntry is a run of consecutive days with recorded activity.
type StreakEntry struct {
	Length    int64  `json:"length"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

// StreaksResult is the user's longest streaks of consecutive activity days.
type StreaksResult struct {
	Entries []StreakEntry `json:"entries"`
}

func (s *InsightsService) GetFunnel(
	ctx context.Context,
	userID pgtype.UUID,
) (FunnelResult, error) {
	rows, err := s.insights.GetFunnel(ctx, userID)
	if err != nil {
		return FunnelResult{}, fmt.Errorf("get funnel: %w", err)
	}

	entries := make([]FunnelEntry, 0, len(rows))
	var total int64
	for _, row := range rows {
		entries = append(entries, FunnelEntry{
			Status: row.Status,
			Count:  row.Count,
		})
		total += row.Count
	}

	return FunnelResult{Entries: entries, Total: total}, nil
}

func (s *InsightsService) GetHeatmap(
	ctx context.Context,
	userID pgtype.UUID,
	fromDate, toDate time.Time,
) (HeatmapResult, error) {
	fromDate = fromDate.UTC().Truncate(24 * time.Hour)
	toDate = toDate.UTC().Truncate(24 * time.Hour)

	rows, err := s.insights.GetHeatmap(ctx, generateddb.GetHeatmapParams{
		UserID:   userID,
		FromDate: pgtype.Timestamptz{Time: fromDate, Valid: true},
		ToDate:   pgtype.Timestamptz{Time: toDate, Valid: true},
	})
	if err != nil {
		return HeatmapResult{}, fmt.Errorf("get heatmap: %w", err)
	}

	entries := make([]HeatmapEntry, 0, len(rows))
	for _, row := range rows {
		day := ""
		if row.Day.Valid {
			day = row.Day.Time.Format("2006-01-02")
		}
		entries = append(entries, HeatmapEntry{
			Day:           day,
			ActivityCount: row.ActivityCount,
		})
	}

	return HeatmapResult{
		From:    fromDate.Format("2006-01-02"),
		To:      toDate.Format("2006-01-02"),
		Entries: entries,
	}, nil
}

func (s *InsightsService) GetTimeInStage(
	ctx context.Context,
	userID pgtype.UUID,
) (TimeInStageResult, error) {
	rows, err := s.insights.GetTimeInStage(ctx, userID)
	if err != nil {
		return TimeInStageResult{}, fmt.Errorf("get time in stage: %w", err)
	}

	entries := make([]TimeInStageEntry, 0, len(rows))
	for _, row := range rows {
		status := ""
		if row.Status != nil {
			status = *row.Status
		}

		entries = append(entries, TimeInStageEntry{
			Status:      status,
			Transitions: row.Transitions,
			AvgDays:     row.AvgDays,
		})
	}

	return TimeInStageResult{Entries: entries}, nil
}

func (s *InsightsService) GetStreaks(
	ctx context.Context,
	userID pgtype.UUID,
) (StreaksResult, error) {
	rows, err := s.insights.GetStreaks(ctx, userID)
	if err != nil {
		return StreaksResult{}, fmt.Errorf("get streaks: %w", err)
	}

	entries := make([]StreakEntry, 0, len(rows))
	for _, row := range rows {
		startDate := ""
		if row.StartDate.Valid {
			startDate = row.StartDate.Time.Format("2006-01-02")
		}
		endDate := ""
		if row.EndDate.Valid {
			endDate = row.EndDate.Time.Format("2006-01-02")
		}

		entries = append(entries, StreakEntry{
			Length:    row.Length,
			StartDate: startDate,
			EndDate:   endDate,
		})
	}

	return StreaksResult{Entries: entries}, nil
}
