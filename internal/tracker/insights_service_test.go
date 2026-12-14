package tracker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

type insightsRepoMock struct {
	funnelFn      func(context.Context, pgtype.UUID) ([]generateddb.GetFunnelRow, error)
	heatmapFn     func(context.Context, generateddb.GetHeatmapParams) ([]generateddb.GetHeatmapRow, error)
	timeInStageFn func(context.Context, pgtype.UUID) ([]generateddb.GetTimeInStageRow, error)
	streaksFn     func(context.Context, pgtype.UUID) ([]generateddb.GetStreaksRow, error)
}

func (m *insightsRepoMock) GetFunnel(ctx context.Context, userID pgtype.UUID) ([]generateddb.GetFunnelRow, error) {
	if m.funnelFn != nil {
		return m.funnelFn(ctx, userID)
	}
	return nil, nil
}

func (m *insightsRepoMock) GetHeatmap(ctx context.Context, arg generateddb.GetHeatmapParams) ([]generateddb.GetHeatmapRow, error) {
	if m.heatmapFn != nil {
		return m.heatmapFn(ctx, arg)
	}
	return nil, nil
}

func (m *insightsRepoMock) GetTimeInStage(ctx context.Context, userID pgtype.UUID) ([]generateddb.GetTimeInStageRow, error) {
	if m.timeInStageFn != nil {
		return m.timeInStageFn(ctx, userID)
	}
	return nil, nil
}

func (m *insightsRepoMock) GetStreaks(ctx context.Context, userID pgtype.UUID) ([]generateddb.GetStreaksRow, error) {
	if m.streaksFn != nil {
		return m.streaksFn(ctx, userID)
	}
	return nil, nil
}

func TestInsightsFunnel(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}

	repo := &insightsRepoMock{
		funnelFn: func(context.Context, pgtype.UUID) ([]generateddb.GetFunnelRow, error) {
			return []generateddb.GetFunnelRow{
				{Status: "applied", Count: 5},
				{Status: "interview", Count: 3},
				{Status: "rejected", Count: 2},
			}, nil
		},
	}

	service := NewInsightsService(repo)
	result, err := service.GetFunnel(context.Background(), userID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Total != 10 {
		t.Fatalf("expected total 10, got %d", result.Total)
	}
	if len(result.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(result.Entries))
	}
	if result.Entries[0].Status != "applied" || result.Entries[0].Count != 5 {
		t.Fatalf("unexpected first entry: %+v", result.Entries[0])
	}
}

func TestInsightsFunnelDatabaseError(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}

	repo := &insightsRepoMock{
		funnelFn: func(context.Context, pgtype.UUID) ([]generateddb.GetFunnelRow, error) {
			return nil, errors.New("connection failed")
		},
	}

	service := NewInsightsService(repo)
	_, err := service.GetFunnel(context.Background(), userID)
	if err == nil || !strings.Contains(err.Error(), "connection failed") {
		t.Fatalf("expected wrapped error, got %v", err)
	}
}

func TestInsightsHeatmap(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 7, 23, 59, 59, 0, time.UTC)

	repo := &insightsRepoMock{
		heatmapFn: func(context.Context, generateddb.GetHeatmapParams) ([]generateddb.GetHeatmapRow, error) {
			return []generateddb.GetHeatmapRow{
				{Day: pgtype.Date{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Valid: true}, ActivityCount: 3},
				{Day: pgtype.Date{Time: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), Valid: true}, ActivityCount: 1},
			}, nil
		},
	}

	service := NewInsightsService(repo)
	result, err := service.GetHeatmap(context.Background(), userID, from, to)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.From != "2026-12-01" || result.To != "2026-12-07" {
		t.Fatalf("unexpected range: %s - %s", result.From, result.To)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(result.Entries))
	}
	if result.Entries[0].Day != "2026-12-01" || result.Entries[0].ActivityCount != 3 {
		t.Fatalf("unexpected first entry: %+v", result.Entries[0])
	}
}

func TestInsightsTimeInStage(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}

	repo := &insightsRepoMock{
		timeInStageFn: func(context.Context, pgtype.UUID) ([]generateddb.GetTimeInStageRow, error) {
			return []generateddb.GetTimeInStageRow{
				{Status: strPtr("applied"), Transitions: 5, AvgDays: 3.5},
				{Status: strPtr("interview"), Transitions: 2, AvgDays: 7.0},
			}, nil
		},
	}

	service := NewInsightsService(repo)
	result, err := service.GetTimeInStage(context.Background(), userID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(result.Entries))
	}
	if result.Entries[0].Status != "applied" || result.Entries[0].AvgDays != 3.5 {
		t.Fatalf("unexpected first entry: %+v", result.Entries[0])
	}
}

func TestInsightsStreaks(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}

	day1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	repo := &insightsRepoMock{
		streaksFn: func(context.Context, pgtype.UUID) ([]generateddb.GetStreaksRow, error) {
			return []generateddb.GetStreaksRow{
				{Length: 2, StartDate: pgtype.Date{Time: day1, Valid: true}, EndDate: pgtype.Date{Time: day2, Valid: true}},
			}, nil
		},
	}

	service := NewInsightsService(repo)
	result, err := service.GetStreaks(context.Background(), userID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(result.Entries))
	}
	if result.Entries[0].Length != 2 || result.Entries[0].StartDate != "2026-12-01" || result.Entries[0].EndDate != "2026-12-02" {
		t.Fatalf("unexpected streak entry: %+v", result.Entries[0])
	}
}

func TestInsightsStreaksEmpty(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}

	repo := &insightsRepoMock{
		streaksFn: func(context.Context, pgtype.UUID) ([]generateddb.GetStreaksRow, error) {
			return []generateddb.GetStreaksRow{}, nil
		},
	}

	service := NewInsightsService(repo)
	result, err := service.GetStreaks(context.Background(), userID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Entries) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(result.Entries))
	}
}

func strPtr(s string) *string { return &s }
