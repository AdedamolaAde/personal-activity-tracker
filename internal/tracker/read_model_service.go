package tracker

import (
	"context"
	"fmt"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	dashboardReminderLimit = 5
	dashboardActivityLimit = 5
)

type ReadModelService struct {
	store *Store
}

func NewReadModelService(store *Store) *ReadModelService {
	return &ReadModelService{store: store}
}

type Dashboard struct {
	Summary           generateddb.GetDashboardSummaryRow              `json:"summary"`
	UpcomingReminders []generateddb.ListDashboardUpcomingRemindersRow `json:"upcoming_reminders"`
	RecentActivities  []generateddb.Activity                          `json:"recent_activities"`
}

type ListAgendaInput struct {
	From       pgtype.Timestamptz
	To         pgtype.Timestamptz
	PageOffset int32
	PageLimit  int32
}

type AgendaResult struct {
	Items []generateddb.ListAgendaItemsRow `json:"items"`
	Total int64                            `json:"-"`
}

func (s *ReadModelService) Dashboard(
	ctx context.Context,
	userID pgtype.UUID,
) (Dashboard, error) {
	summary, err := s.store.GetDashboardSummary(ctx, userID)
	if err != nil {
		return Dashboard{}, fmt.Errorf("get dashboard summary: %w", err)
	}

	reminders, err := s.store.ListDashboardUpcomingReminders(
		ctx,
		generateddb.ListDashboardUpcomingRemindersParams{
			UserID:    userID,
			PageLimit: dashboardReminderLimit,
		},
	)
	if err != nil {
		return Dashboard{}, fmt.Errorf("list dashboard reminders: %w", err)
	}

	activities, err := s.store.ListDashboardRecentActivities(
		ctx,
		generateddb.ListDashboardRecentActivitiesParams{
			UserID:    userID,
			PageLimit: dashboardActivityLimit,
		},
	)
	if err != nil {
		return Dashboard{}, fmt.Errorf("list dashboard activities: %w", err)
	}

	return Dashboard{
		Summary:           summary,
		UpcomingReminders: reminders,
		RecentActivities:  activities,
	}, nil
}

func (s *ReadModelService) ListAgenda(
	ctx context.Context,
	userID pgtype.UUID,
	input ListAgendaInput,
) (AgendaResult, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return AgendaResult{}, err
	}

	if input.PageLimit == 0 {
		input.PageLimit = defaultPageSize
	}

	if input.PageLimit > maxPageSize {
		input.PageLimit = maxPageSize
	}

	if input.From.Valid && input.To.Valid &&
		input.From.Time.After(input.To.Time) {
		return AgendaResult{}, fmt.Errorf(
			"%w: from must be before or equal to to",
			ErrInvalidInput,
		)
	}

	params := generateddb.ListAgendaItemsParams{
		UserID:     userID,
		FromTime:   input.From,
		ToTime:     input.To,
		PageOffset: input.PageOffset,
		PageLimit:  input.PageLimit,
	}

	items, err := s.store.ListAgendaItems(ctx, params)
	if err != nil {
		return AgendaResult{}, fmt.Errorf("list agenda items: %w", err)
	}

	total, err := s.store.CountAgendaItems(
		ctx,
		generateddb.CountAgendaItemsParams{
			UserID:   userID,
			FromTime: input.From,
			ToTime:   input.To,
		},
	)
	if err != nil {
		return AgendaResult{}, fmt.Errorf("count agenda items: %w", err)
	}

	if items == nil {
		items = []generateddb.ListAgendaItemsRow{}
	}

	return AgendaResult{
		Items: items,
		Total: total,
	}, nil
}

// Keep the time package available for future read-model date calculations.
var _ = time.RFC3339
