package tracker

import (
	"context"

	"github.com/jackc/pgx/v5"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

type applicationRepoMock struct {
	createFn      func(context.Context, generateddb.CreateApplicationParams) (generateddb.Application, error)
	getFn         func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error)
	listFn        func(context.Context, generateddb.ListApplicationsParams) ([]generateddb.Application, error)
	countFn       func(context.Context, generateddb.CountApplicationsParams) (int64, error)
	updateFn      func(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error)
	archiveFn     func(context.Context, generateddb.ArchiveApplicationParams) (int64, error)
	listEventsFn  func(context.Context, generateddb.ListApplicationEventsParams) ([]generateddb.ApplicationEvent, error)
	createEventFn func(context.Context, generateddb.CreateApplicationEventParams) (generateddb.ApplicationEvent, error)
}

func (m *applicationRepoMock) CreateApplication(ctx context.Context, p generateddb.CreateApplicationParams) (generateddb.Application, error) {
	return m.createFn(ctx, p)
}

func (m *applicationRepoMock) GetApplicationByID(ctx context.Context, p generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
	if m.getFn == nil {
		return generateddb.Application{}, pgx.ErrNoRows
	}
	return m.getFn(ctx, p)
}

func (m *applicationRepoMock) ListApplications(ctx context.Context, p generateddb.ListApplicationsParams) ([]generateddb.Application, error) {
	return m.listFn(ctx, p)
}

func (m *applicationRepoMock) CountApplications(ctx context.Context, p generateddb.CountApplicationsParams) (int64, error) {
	if m.countFn == nil {
		return 0, nil
	}
	return m.countFn(ctx, p)
}

func (m *applicationRepoMock) UpdateApplication(ctx context.Context, p generateddb.UpdateApplicationParams) (generateddb.Application, error) {
	return m.updateFn(ctx, p)
}

func (m *applicationRepoMock) ArchiveApplication(ctx context.Context, p generateddb.ArchiveApplicationParams) (int64, error) {
	return m.archiveFn(ctx, p)
}

func (m *applicationRepoMock) ListApplicationEvents(ctx context.Context, p generateddb.ListApplicationEventsParams) ([]generateddb.ApplicationEvent, error) {
	if m.listEventsFn == nil {
		return []generateddb.ApplicationEvent{}, nil
	}
	return m.listEventsFn(ctx, p)
}

func (m *applicationRepoMock) CreateApplicationEvent(ctx context.Context, p generateddb.CreateApplicationEventParams) (generateddb.ApplicationEvent, error) {
	if m.createEventFn == nil {
		return generateddb.ApplicationEvent{}, nil
	}
	return m.createEventFn(ctx, p)
}

type taskRepoMock struct {
	createFn  func(context.Context, generateddb.CreateTaskParams) (generateddb.Task, error)
	getFn     func(context.Context, generateddb.GetTaskByIDParams) (generateddb.Task, error)
	listFn    func(context.Context, generateddb.ListTasksParams) ([]generateddb.Task, error)
	countFn   func(context.Context, generateddb.CountTasksParams) (int64, error)
	updateFn  func(context.Context, generateddb.UpdateTaskParams) (generateddb.Task, error)
	archiveFn func(context.Context, generateddb.ArchiveTaskParams) (int64, error)
}

func (m *taskRepoMock) CreateTask(ctx context.Context, p generateddb.CreateTaskParams) (generateddb.Task, error) {
	return m.createFn(ctx, p)
}

func (m *taskRepoMock) GetTaskByID(ctx context.Context, p generateddb.GetTaskByIDParams) (generateddb.Task, error) {
	if m.getFn == nil {
		return generateddb.Task{}, pgx.ErrNoRows
	}
	return m.getFn(ctx, p)
}

func (m *taskRepoMock) ListTasks(ctx context.Context, p generateddb.ListTasksParams) ([]generateddb.Task, error) {
	return m.listFn(ctx, p)
}

func (m *taskRepoMock) CountTasks(ctx context.Context, p generateddb.CountTasksParams) (int64, error) {
	if m.countFn == nil {
		return 0, nil
	}
	return m.countFn(ctx, p)
}

func (m *taskRepoMock) UpdateTask(ctx context.Context, p generateddb.UpdateTaskParams) (generateddb.Task, error) {
	return m.updateFn(ctx, p)
}

func (m *taskRepoMock) ArchiveTask(ctx context.Context, p generateddb.ArchiveTaskParams) (int64, error) {
	return m.archiveFn(ctx, p)
}

type activityRepoMock struct {
	createFn func(context.Context, generateddb.CreateActivityParams) (generateddb.Activity, error)
	getFn    func(context.Context, generateddb.GetActivityByIDParams) (generateddb.Activity, error)
	listFn   func(context.Context, generateddb.ListActivitiesParams) ([]generateddb.Activity, error)
	countFn  func(context.Context, generateddb.CountActivitiesParams) (int64, error)
}

func (m *activityRepoMock) CreateActivity(ctx context.Context, p generateddb.CreateActivityParams) (generateddb.Activity, error) {
	return m.createFn(ctx, p)
}

func (m *activityRepoMock) GetActivityByID(ctx context.Context, p generateddb.GetActivityByIDParams) (generateddb.Activity, error) {
	return m.getFn(ctx, p)
}

func (m *activityRepoMock) ListActivities(ctx context.Context, p generateddb.ListActivitiesParams) ([]generateddb.Activity, error) {
	return m.listFn(ctx, p)
}

func (m *activityRepoMock) CountActivities(ctx context.Context, p generateddb.CountActivitiesParams) (int64, error) {
	if m.countFn == nil {
		return 0, nil
	}
	return m.countFn(ctx, p)
}

type reminderRepoMock struct {
	createFn  func(context.Context, generateddb.CreateReminderParams) (generateddb.Reminder, error)
	getFn     func(context.Context, generateddb.GetReminderByIDParams) (generateddb.Reminder, error)
	listFn    func(context.Context, generateddb.ListRemindersParams) ([]generateddb.Reminder, error)
	countFn   func(context.Context, generateddb.CountRemindersParams) (int64, error)
	ackFn     func(context.Context, generateddb.AcknowledgeReminderParams) (generateddb.Reminder, error)
	cancelFn  func(context.Context, generateddb.CancelReminderParams) (generateddb.Reminder, error)
	claimFn   func(context.Context, int32) ([]generateddb.Reminder, error)
	sentFn    func(context.Context, pgtype.UUID) (int64, error)
	failedFn  func(context.Context, generateddb.MarkReminderFailedParams) (generateddb.Reminder, error)
	recoverFn func(context.Context) (int64, error)
	queueFn   func(context.Context) (generateddb.GetReminderQueueStatsRow, error)
	userFn    func(context.Context, pgtype.UUID) (generateddb.User, error)
}

func (m *reminderRepoMock) CreateReminder(ctx context.Context, p generateddb.CreateReminderParams) (generateddb.Reminder, error) {
	if m.createFn == nil {
		return generateddb.Reminder{}, nil
	}
	return m.createFn(ctx, p)
}

func (m *reminderRepoMock) GetReminderByID(ctx context.Context, p generateddb.GetReminderByIDParams) (generateddb.Reminder, error) {
	if m.getFn == nil {
		return generateddb.Reminder{}, nil
	}
	return m.getFn(ctx, p)
}

func (m *reminderRepoMock) ListReminders(ctx context.Context, p generateddb.ListRemindersParams) ([]generateddb.Reminder, error) {
	if m.listFn == nil {
		return nil, nil
	}
	return m.listFn(ctx, p)
}

func (m *reminderRepoMock) CountReminders(ctx context.Context, p generateddb.CountRemindersParams) (int64, error) {
	if m.countFn == nil {
		return 0, nil
	}
	return m.countFn(ctx, p)
}

func (m *reminderRepoMock) AcknowledgeReminder(ctx context.Context, p generateddb.AcknowledgeReminderParams) (generateddb.Reminder, error) {
	if m.ackFn == nil {
		return generateddb.Reminder{}, nil
	}
	return m.ackFn(ctx, p)
}

func (m *reminderRepoMock) CancelReminder(ctx context.Context, p generateddb.CancelReminderParams) (generateddb.Reminder, error) {
	if m.cancelFn == nil {
		return generateddb.Reminder{}, nil
	}
	return m.cancelFn(ctx, p)
}

func (m *reminderRepoMock) ClaimDueReminders(ctx context.Context, batchSize int32) ([]generateddb.Reminder, error) {
	if m.claimFn == nil {
		return nil, nil
	}
	return m.claimFn(ctx, batchSize)
}

func (m *reminderRepoMock) MarkReminderSent(ctx context.Context, id pgtype.UUID) (int64, error) {
	if m.sentFn == nil {
		return 1, nil
	}
	return m.sentFn(ctx, id)
}

func (m *reminderRepoMock) MarkReminderFailed(ctx context.Context, p generateddb.MarkReminderFailedParams) (generateddb.Reminder, error) {
	if m.failedFn == nil {
		return generateddb.Reminder{}, nil
	}
	return m.failedFn(ctx, p)
}

func (m *reminderRepoMock) RecoverStuckReminders(ctx context.Context) (int64, error) {
	if m.recoverFn == nil {
		return 0, nil
	}
	return m.recoverFn(ctx)
}

func (m *reminderRepoMock) GetReminderQueueStats(ctx context.Context) (generateddb.GetReminderQueueStatsRow, error) {
	if m.queueFn == nil {
		return generateddb.GetReminderQueueStatsRow{}, nil
	}
	return m.queueFn(ctx)
}

func (m *reminderRepoMock) GetUserByID(ctx context.Context, id pgtype.UUID) (generateddb.User, error) {
	if m.userFn == nil {
		return generateddb.User{ID: id}, nil
	}
	return m.userFn(ctx, id)
}

func patchValue[T any](value T) patchField[T] {
	return patchField[T]{Present: true, Value: value}
}
