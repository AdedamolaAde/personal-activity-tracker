package tracker

import (
	"context"
	"net/http"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

func newTestReminderHandler(repo *reminderRepoMock) *ReminderHandler {
	return NewReminderHandler(NewReminderService(repo))
}

func TestScheduleApplicationReminderHandlerSuccess(t *testing.T) {
	repo := &reminderRepoMock{
		createFn: func(
			_ context.Context,
			params generateddb.CreateReminderParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{
				ID:            handlerTestRecordID,
				UserID:        params.UserID,
				ApplicationID: params.ApplicationID,
				RemindAt:      params.RemindAt,
				DeliverAfter:  params.DeliverAfter,
				Channel:       "in_app",
				Status:        "pending",
			}, nil
		},
	}

	handler := newTestReminderHandler(repo)
	reminderID := handlerTestRecordID.String()

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications/{applicationID}/reminders",
		"/applications/"+reminderID+"/reminders",
		`{"remind_at":"2030-01-02T03:04:05Z"}`,
		handler.ScheduleForApplication,
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	response := decodeHandlerResponse[reminderResponse](t, recorder)
	if response.ID != reminderID {
		t.Fatalf("expected reminder id %q, got %q", reminderID, response.ID)
	}
	if response.Status != "pending" {
		t.Fatalf("expected pending status, got %q", response.Status)
	}
}

func TestScheduleTaskReminderHandlerRequiresRemindAt(t *testing.T) {
	handler := newTestReminderHandler(&reminderRepoMock{})

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/tasks/{taskID}/reminders",
		"/tasks/"+handlerTestRecordID.String()+"/reminders",
		`{}`,
		handler.ScheduleForTask,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestScheduleReminderHandlerInvalidID(t *testing.T) {
	handler := newTestReminderHandler(&reminderRepoMock{})

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications/{applicationID}/reminders",
		"/applications/not-a-uuid/reminders",
		`{"remind_at":"2030-01-02T03:04:05Z"}`,
		handler.ScheduleForApplication,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestListRemindersHandlerSuccess(t *testing.T) {
	repo := &reminderRepoMock{
		listFn: func(
			_ context.Context,
			params generateddb.ListRemindersParams,
		) ([]generateddb.Reminder, error) {
			return []generateddb.Reminder{
				{
					ID:           handlerTestRecordID,
					UserID:       params.UserID,
					RemindAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
					DeliverAfter: pgtype.Timestamptz{Time: time.Now(), Valid: true},
					Channel:      "in_app",
					Status:       "sent",
				},
			}, nil
		},
		countFn: func(context.Context, generateddb.CountRemindersParams) (int64, error) {
			return 4, nil
		},
	}

	handler := newTestReminderHandler(repo)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/reminders",
		"/reminders?unread=true&limit=10",
		"",
		handler.ListReminders,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerEnvelope[[]reminderResponse](t, recorder)
	if len(envelope.Data) != 1 || envelope.Data[0].Status != "sent" {
		t.Fatalf("unexpected reminder list: %+v", envelope.Data)
	}
	assertListMeta(t, envelope.Meta.Page, envelope.Meta.PageSize, envelope.Meta.Total, 1, 10, 4)
}

func TestListRemindersHandlerInvalidUnread(t *testing.T) {
	handler := newTestReminderHandler(&reminderRepoMock{})

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/reminders",
		"/reminders?unread=maybe",
		"",
		handler.ListReminders,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestGetReminderHandlerInvalidID(t *testing.T) {
	handler := newTestReminderHandler(&reminderRepoMock{})

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/reminders/{reminderID}",
		"/reminders/not-a-uuid",
		"",
		handler.GetReminder,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestAcknowledgeReminderHandlerRequiresTrue(t *testing.T) {
	handler := newTestReminderHandler(&reminderRepoMock{})

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPatch,
		"/reminders/{reminderID}",
		"/reminders/"+handlerTestRecordID.String(),
		`{"acknowledged":false}`,
		handler.AcknowledgeReminder,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestAcknowledgeReminderHandlerSuccess(t *testing.T) {
	repo := &reminderRepoMock{
		ackFn: func(
			_ context.Context,
			params generateddb.AcknowledgeReminderParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{
				ID:             params.ID,
				UserID:         params.UserID,
				Status:         "sent",
				AcknowledgedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}, nil
		},
	}

	handler := newTestReminderHandler(repo)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPatch,
		"/reminders/{reminderID}",
		"/reminders/"+handlerTestRecordID.String(),
		`{"acknowledged":true}`,
		handler.AcknowledgeReminder,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCancelReminderHandlerSuccess(t *testing.T) {
	repo := &reminderRepoMock{
		cancelFn: func(
			_ context.Context,
			params generateddb.CancelReminderParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{
				ID:     params.ID,
				UserID: params.UserID,
				Status: "cancelled",
			}, nil
		},
	}

	handler := newTestReminderHandler(repo)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodDelete,
		"/reminders/{reminderID}",
		"/reminders/"+handlerTestRecordID.String(),
		"",
		handler.CancelReminder,
	)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d: %s", recorder.Code, recorder.Body.String())
	}
}
