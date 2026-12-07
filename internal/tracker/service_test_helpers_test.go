package tracker

import (
	"context"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
)

type applicationRepoMock struct {
	createFn  func(context.Context, generateddb.CreateApplicationParams) (generateddb.Application, error)
	getFn     func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error)
	listFn    func(context.Context, generateddb.ListApplicationsParams) ([]generateddb.Application, error)
	updateFn  func(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error)
	archiveFn func(context.Context, generateddb.ArchiveApplicationParams) (int64, error)
}

func (m *applicationRepoMock) CreateApplication(ctx context.Context, p generateddb.CreateApplicationParams) (generateddb.Application, error) {
	return m.createFn(ctx, p)
}

func (m *applicationRepoMock) GetApplicationByID(ctx context.Context, p generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
	return m.getFn(ctx, p)
}

func (m *applicationRepoMock) ListApplications(ctx context.Context, p generateddb.ListApplicationsParams) ([]generateddb.Application, error) {
	return m.listFn(ctx, p)
}

func (m *applicationRepoMock) UpdateApplication(ctx context.Context, p generateddb.UpdateApplicationParams) (generateddb.Application, error) {
	return m.updateFn(ctx, p)
}

func (m *applicationRepoMock) ArchiveApplication(ctx context.Context, p generateddb.ArchiveApplicationParams) (int64, error) {
	return m.archiveFn(ctx, p)
}

type taskRepoMock struct {
	createFn  func(context.Context, generateddb.CreateTaskParams) (generateddb.Task, error)
	getFn     func(context.Context, generateddb.GetTaskByIDParams) (generateddb.Task, error)
	listFn    func(context.Context, generateddb.ListTasksParams) ([]generateddb.Task, error)
	updateFn  func(context.Context, generateddb.UpdateTaskParams) (generateddb.Task, error)
	archiveFn func(context.Context, generateddb.ArchiveTaskParams) (int64, error)
}

func (m *taskRepoMock) CreateTask(ctx context.Context, p generateddb.CreateTaskParams) (generateddb.Task, error) {
	return m.createFn(ctx, p)
}

func (m *taskRepoMock) GetTaskByID(ctx context.Context, p generateddb.GetTaskByIDParams) (generateddb.Task, error) {
	return m.getFn(ctx, p)
}

func (m *taskRepoMock) ListTasks(ctx context.Context, p generateddb.ListTasksParams) ([]generateddb.Task, error) {
	return m.listFn(ctx, p)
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
