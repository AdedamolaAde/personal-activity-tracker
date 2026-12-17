package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/idempotency"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/ratelimit"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/tracker"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestAPIListenAddressUsesPortEnvironment(t *testing.T) {
	t.Setenv("PORT", "")
	if got := apiListenAddress(); got != ":8080" {
		t.Fatalf("apiListenAddress() = %q, want %q", got, ":8080")
	}

	t.Setenv("PORT", "10000")
	if got := apiListenAddress(); got != ":10000" {
		t.Fatalf("apiListenAddress() = %q, want %q", got, ":10000")
	}
}

// -----------------------------------------------------------------------------
// Test IDs and credentials
// -----------------------------------------------------------------------------

var (
	integrationUserID = pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	integrationSessionID = pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	integrationAccessTokenID = pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}
	integrationApplicationID = pgtype.UUID{
		Bytes: [16]byte{4},
		Valid: true,
	}
	integrationTaskID = pgtype.UUID{
		Bytes: [16]byte{5},
		Valid: true,
	}
	integrationActivityID = pgtype.UUID{
		Bytes: [16]byte{6},
		Valid: true,
	}
	integrationReminderID = pgtype.UUID{
		Bytes: [16]byte{7},
		Valid: true,
	}

	integrationProjectID = pgtype.UUID{
		Bytes: [16]byte{8},
		Valid: true,
	}

	integrationCompanyID = pgtype.UUID{
		Bytes: [16]byte{9},
		Valid: true,
	}

	integrationApplicationEventID = pgtype.UUID{
		Bytes: [16]byte{10},
		Valid: true,
	}
)

const (
	integrationSessionToken = "integration-session-token"
	integrationAccessToken  = "integration-access-token"
)

// -----------------------------------------------------------------------------
// Authentication repository fakes
// -----------------------------------------------------------------------------

type integrationUserRepository struct{}

func (r *integrationUserRepository) CreateUser(
	context.Context,
	generateddb.CreateUserParams,
) (generateddb.User, error) {
	return generateddb.User{}, nil
}

func (r *integrationUserRepository) GetUserByEmail(
	context.Context,
	string,
) (generateddb.User, error) {
	return generateddb.User{}, pgx.ErrNoRows
}

func (r *integrationUserRepository) GetUserByID(
	_ context.Context,
	id pgtype.UUID,
) (generateddb.User, error) {
	return generateddb.User{
		ID:                     id,
		Email:                  "integration@example.com",
		DisplayName:            "Integration User",
		Timezone:               "Africa/Lagos",
		EmailReminders:         false,
		ReminderOffsetsMinutes: []int32{10080, 2880, 1440},
		CreatedAt:              pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		UpdatedAt:              pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	}, nil
}

func (r *integrationUserRepository) UpdateUserProfile(
	_ context.Context,
	arg generateddb.UpdateUserProfileParams,
) (generateddb.User, error) {
	user := generateddb.User{
		ID:                     arg.ID,
		Email:                  "integration@example.com",
		DisplayName:            "Integration User",
		Timezone:               "Africa/Lagos",
		EmailReminders:         false,
		ReminderOffsetsMinutes: []int32{10080, 2880, 1440},
		CreatedAt:              pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		UpdatedAt:              pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	}

	if arg.DisplayName != nil {
		user.DisplayName = *arg.DisplayName
	}
	if arg.Timezone != nil {
		user.Timezone = *arg.Timezone
	}
	if arg.EmailReminders != nil {
		user.EmailReminders = *arg.EmailReminders
	}
	if arg.ReminderOffsetsMinutes != nil {
		user.ReminderOffsetsMinutes = arg.ReminderOffsetsMinutes
	}

	return user, nil
}

type integrationSessionRepository struct {
	session       generateddb.Session
	expectedHash  string
	getErr        error
	lastUsedCalls int
}

func (r *integrationSessionRepository) CreateSession(
	context.Context,
	generateddb.CreateSessionParams,
) (generateddb.Session, error) {
	return generateddb.Session{}, nil
}

func (r *integrationSessionRepository) GetSessionByTokenHash(
	_ context.Context,
	tokenHash string,
) (generateddb.Session, error) {
	if r.getErr != nil {
		return generateddb.Session{}, r.getErr
	}

	if tokenHash != r.expectedHash {
		return generateddb.Session{}, pgx.ErrNoRows
	}

	return r.session, nil
}

func (r *integrationSessionRepository) DeleteSession(
	context.Context,
	pgtype.UUID,
) error {
	return nil
}

func (r *integrationSessionRepository) UpdateSessionLastUsed(
	context.Context,
	pgtype.UUID,
) error {
	r.lastUsedCalls++
	return nil
}

func (r *integrationSessionRepository) ListActiveSessionsForUser(
	context.Context,
	pgtype.UUID,
) ([]generateddb.ListActiveSessionsForUserRow, error) {
	return nil, nil
}

func (r *integrationSessionRepository) DeleteSessionForUser(
	context.Context,
	generateddb.DeleteSessionForUserParams,
) (int64, error) {
	return 1, nil
}

type integrationAccessTokenRepository struct {
	token         generateddb.AccessToken
	expectedHash  string
	getErr        error
	lastUsedCalls int
}

func (r *integrationAccessTokenRepository) CreateAccessToken(
	context.Context,
	generateddb.CreateAccessTokenParams,
) (generateddb.AccessToken, error) {
	return generateddb.AccessToken{}, nil
}

func (r *integrationAccessTokenRepository) GetAccessTokenByHash(
	_ context.Context,
	tokenHash string,
) (generateddb.AccessToken, error) {
	if r.getErr != nil {
		return generateddb.AccessToken{}, r.getErr
	}

	if tokenHash != r.expectedHash {
		return generateddb.AccessToken{}, pgx.ErrNoRows
	}

	return r.token, nil
}

func (r *integrationAccessTokenRepository) ListAccessTokensForUser(
	context.Context,
	pgtype.UUID,
) ([]generateddb.ListAccessTokensForUserRow, error) {
	return nil, nil
}

func (r *integrationAccessTokenRepository) RevokeAccessTokenForUser(
	context.Context,
	generateddb.RevokeAccessTokenForUserParams,
) (int64, error) {
	return 1, nil
}

func (r *integrationAccessTokenRepository) UpdateAccessTokenLastUsed(
	context.Context,
	pgtype.UUID,
) error {
	r.lastUsedCalls++
	return nil
}

// -----------------------------------------------------------------------------
// Tracker repository fakes
// -----------------------------------------------------------------------------

type integrationApplicationRepository struct {
	listCalled   bool
	listUserID   pgtype.UUID
	createCalled bool

	getCalled bool
	getID     pgtype.UUID
	getUserID pgtype.UUID

	updateCalled  bool
	updateID      pgtype.UUID
	updateUserID  pgtype.UUID
	updateVersion int32

	archiveCalled bool
	archiveID     pgtype.UUID
	archiveUserID pgtype.UUID

	createEventCalled bool
	createEventID     pgtype.UUID
	createEventUserID pgtype.UUID
	createEventType   string

	listEventsCalled bool
	listEventsID     pgtype.UUID
	listEventsUserID pgtype.UUID
}

func (r *integrationApplicationRepository) CreateApplication(
	context.Context,
	generateddb.CreateApplicationParams,
) (generateddb.Application, error) {
	r.createCalled = true
	return generateddb.Application{}, nil
}

func (r *integrationApplicationRepository) GetApplicationByID(
	_ context.Context,
	arg generateddb.GetApplicationByIDParams,
) (generateddb.Application, error) {
	r.getCalled = true
	r.getID = arg.ID
	r.getUserID = arg.UserID

	return generateddb.Application{
		ID:        arg.ID,
		UserID:    arg.UserID,
		RoleTitle: "Backend Developer",
		Status:    "preparing",
		Priority:  "high",
		Metadata:  []byte("{}"),
		Tags:      []string{},
		Version:   1,
	}, nil
}

func (r *integrationApplicationRepository) ListApplications(
	_ context.Context,
	arg generateddb.ListApplicationsParams,
) ([]generateddb.Application, error) {
	r.listCalled = true
	r.listUserID = arg.UserID
	return []generateddb.Application{}, nil
}

func (r *integrationApplicationRepository) CountApplications(
	_ context.Context,
	arg generateddb.CountApplicationsParams,
) (int64, error) {
	return 0, nil
}

func (r *integrationApplicationRepository) UpdateApplication(
	_ context.Context,
	arg generateddb.UpdateApplicationParams,
) (generateddb.Application, error) {
	r.updateCalled = true
	r.updateID = arg.ID
	r.updateUserID = arg.UserID
	r.updateVersion = arg.Version

	return generateddb.Application{
		ID:        arg.ID,
		UserID:    arg.UserID,
		RoleTitle: "Backend Developer",
		Status:    "preparing",
		Priority:  "high",
		Metadata:  []byte("{}"),
		Tags:      []string{},
		Version:   arg.Version,
	}, nil
}

func (r *integrationApplicationRepository) ArchiveApplication(
	_ context.Context,
	arg generateddb.ArchiveApplicationParams,
) (int64, error) {
	r.archiveCalled = true
	r.archiveID = arg.ID
	r.archiveUserID = arg.UserID

	return 1, nil
}

func (r *integrationApplicationRepository) ListApplicationEvents(
	_ context.Context,
	arg generateddb.ListApplicationEventsParams,
) ([]generateddb.ApplicationEvent, error) {
	r.listEventsCalled = true
	r.listEventsID = arg.ApplicationID
	r.listEventsUserID = arg.UserID

	return []generateddb.ApplicationEvent{{
		ID:            integrationApplicationEventID,
		UserID:        arg.UserID,
		ApplicationID: arg.ApplicationID,
		EventType:     "created",
		OccurredAt:    pgtype.Timestamptz{Time: time.Now(), Valid: true},
		CreatedAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}}, nil
}

func (r *integrationApplicationRepository) CreateApplicationEvent(
	_ context.Context,
	arg generateddb.CreateApplicationEventParams,
) (generateddb.ApplicationEvent, error) {
	r.createEventCalled = true
	r.createEventID = arg.ApplicationID
	r.createEventUserID = arg.UserID
	r.createEventType = arg.EventType

	return generateddb.ApplicationEvent{
		ID:            integrationApplicationEventID,
		UserID:        arg.UserID,
		ApplicationID: arg.ApplicationID,
		EventType:     arg.EventType,
		Description:   arg.Description,
		OccurredAt:    arg.OccurredAt,
		CreatedAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}, nil
}

type integrationTaskRepository struct {
	listCalled   bool
	listUserID   pgtype.UUID
	createCalled bool

	getCalled bool
	getID     pgtype.UUID
	getUserID pgtype.UUID

	updateCalled  bool
	updateID      pgtype.UUID
	updateUserID  pgtype.UUID
	updateVersion int32

	archiveCalled bool
	archiveID     pgtype.UUID
	archiveUserID pgtype.UUID
}

func (r *integrationTaskRepository) CreateTask(
	context.Context,
	generateddb.CreateTaskParams,
) (generateddb.Task, error) {
	r.createCalled = true
	return generateddb.Task{}, nil
}

func (r *integrationTaskRepository) GetTaskByID(
	_ context.Context,
	arg generateddb.GetTaskByIDParams,
) (generateddb.Task, error) {
	r.getCalled = true
	r.getID = arg.ID
	r.getUserID = arg.UserID

	return generateddb.Task{
		ID:       arg.ID,
		UserID:   arg.UserID,
		Title:    "Integration test task",
		Status:   "todo",
		Priority: "high",
		Version:  1,
	}, nil
}

func (r *integrationTaskRepository) ListTasks(
	_ context.Context,
	arg generateddb.ListTasksParams,
) ([]generateddb.Task, error) {
	r.listCalled = true
	r.listUserID = arg.UserID
	return []generateddb.Task{}, nil
}

func (r *integrationTaskRepository) CountTasks(
	_ context.Context,
	arg generateddb.CountTasksParams,
) (int64, error) {
	return 0, nil
}

func (r *integrationTaskRepository) UpdateTask(
	_ context.Context,
	arg generateddb.UpdateTaskParams,
) (generateddb.Task, error) {
	r.updateCalled = true
	r.updateID = arg.ID
	r.updateUserID = arg.UserID
	r.updateVersion = arg.Version

	return generateddb.Task{
		ID:       arg.ID,
		UserID:   arg.UserID,
		Title:    arg.Title,
		Status:   arg.Status,
		Priority: arg.Priority,
		Version:  arg.Version,
	}, nil
}

func (r *integrationTaskRepository) ArchiveTask(
	_ context.Context,
	arg generateddb.ArchiveTaskParams,
) (int64, error) {
	r.archiveCalled = true
	r.archiveID = arg.ID
	r.archiveUserID = arg.UserID

	return 1, nil
}

type integrationCompanyRepository struct {
	listCalled   bool
	listUserID   pgtype.UUID
	createCalled bool
	createUserID pgtype.UUID

	getCalled bool
	getID     pgtype.UUID
	getUserID pgtype.UUID

	updateCalled  bool
	updateID      pgtype.UUID
	updateUserID  pgtype.UUID
	updateVersion int32

	archiveCalled bool
	archiveID     pgtype.UUID
	archiveUserID pgtype.UUID
}

func (r *integrationCompanyRepository) CreateCompany(
	_ context.Context,
	arg generateddb.CreateCompanyParams,
) (generateddb.Company, error) {
	r.createCalled = true
	r.createUserID = arg.UserID

	watchStatus := "watching"
	if arg.WatchStatus != nil {
		watchStatus = *arg.WatchStatus
	}

	return generateddb.Company{
		ID:          integrationCompanyID,
		UserID:      arg.UserID,
		Name:        arg.Name,
		WebsiteUrl:  arg.WebsiteUrl,
		CareersUrl:  arg.CareersUrl,
		LinkedinUrl: arg.LinkedinUrl,
		Industry:    arg.Industry,
		Location:    arg.Location,
		Tags:        []string{},
		WatchStatus: watchStatus,
		Version:     1,
	}, nil
}

func (r *integrationCompanyRepository) GetCompanyByID(
	_ context.Context,
	arg generateddb.GetCompanyByIDParams,
) (generateddb.Company, error) {
	r.getCalled = true
	r.getID = arg.ID
	r.getUserID = arg.UserID

	return generateddb.Company{
		ID:          arg.ID,
		UserID:      arg.UserID,
		Name:        "Integration company",
		Tags:        []string{},
		WatchStatus: "watching",
		Version:     1,
	}, nil
}

func (r *integrationCompanyRepository) ListCompanies(
	_ context.Context,
	arg generateddb.ListCompaniesParams,
) ([]generateddb.Company, error) {
	r.listCalled = true
	r.listUserID = arg.UserID

	return []generateddb.Company{}, nil
}

func (r *integrationCompanyRepository) CountCompanies(
	_ context.Context,
	_ generateddb.CountCompaniesParams,
) (int64, error) {
	return 0, nil
}

func (r *integrationCompanyRepository) UpdateCompany(
	_ context.Context,
	arg generateddb.UpdateCompanyParams,
) (generateddb.Company, error) {
	r.updateCalled = true
	r.updateID = arg.ID
	r.updateUserID = arg.UserID
	r.updateVersion = arg.Version

	return generateddb.Company{
		ID:          arg.ID,
		UserID:      arg.UserID,
		Name:        arg.Name,
		WebsiteUrl:  arg.WebsiteUrl,
		CareersUrl:  arg.CareersUrl,
		LinkedinUrl: arg.LinkedinUrl,
		Industry:    arg.Industry,
		Location:    arg.Location,
		Notes:       arg.Notes,
		Tags:        arg.Tags,
		WatchStatus: arg.WatchStatus,
		Version:     arg.Version + 1,
	}, nil
}

func (r *integrationCompanyRepository) ArchiveCompany(
	_ context.Context,
	arg generateddb.ArchiveCompanyParams,
) (int64, error) {
	r.archiveCalled = true
	r.archiveID = arg.ID
	r.archiveUserID = arg.UserID

	return 1, nil
}

type integrationInsightsRepository struct {
	funnelCalled bool

	timeInStageCalled bool

	streaksCalled bool
}

func (r *integrationInsightsRepository) GetFunnel(
	_ context.Context,
	_ pgtype.UUID,
) ([]generateddb.GetFunnelRow, error) {
	r.funnelCalled = true
	return []generateddb.GetFunnelRow{
		{Status: "applied", Count: 1},
	}, nil
}

func (r *integrationInsightsRepository) GetHeatmap(
	_ context.Context,
	_ generateddb.GetHeatmapParams,
) ([]generateddb.GetHeatmapRow, error) {
	return []generateddb.GetHeatmapRow{}, nil
}

func (r *integrationInsightsRepository) GetTimeInStage(
	_ context.Context,
	_ pgtype.UUID,
) ([]generateddb.GetTimeInStageRow, error) {
	r.timeInStageCalled = true
	return []generateddb.GetTimeInStageRow{
		{Status: strPtr("applied"), Transitions: 1, AvgDays: 2.0},
	}, nil
}

func (r *integrationInsightsRepository) GetStreaks(
	_ context.Context,
	_ pgtype.UUID,
) ([]generateddb.GetStreaksRow, error) {
	r.streaksCalled = true
	return []generateddb.GetStreaksRow{}, nil
}

type integrationIdempotencyStore struct {
	getCalled    bool
	getUserID    pgtype.UUID
	getKey       string
	createCalled bool

	getErr    error
	getReturn generateddb.IdempotencyKey
	hasGet    bool
}

func (s *integrationIdempotencyStore) GetIdempotencyKey(
	_ context.Context,
	arg generateddb.GetIdempotencyKeyParams,
) (generateddb.IdempotencyKey, error) {
	s.getCalled = true
	s.getUserID = arg.UserID
	s.getKey = arg.Key

	if s.getErr != nil {
		return generateddb.IdempotencyKey{}, s.getErr
	}

	if s.hasGet {
		return s.getReturn, nil
	}

	return generateddb.IdempotencyKey{}, pgx.ErrNoRows
}

func (s *integrationIdempotencyStore) CreateIdempotencyKey(
	_ context.Context,
	_ generateddb.CreateIdempotencyKeyParams,
) error {
	s.createCalled = true
	return nil
}

func (s *integrationIdempotencyStore) DeleteExpiredIdempotencyKeys(
	_ context.Context,
	_ pgtype.Timestamptz,
) error {
	return nil
}

type integrationReminderRepository struct {
	listCalled     bool
	listUserID     pgtype.UUID
	scheduleCalled bool
}

func (r *integrationReminderRepository) CreateReminder(
	_ context.Context,
	arg generateddb.CreateReminderParams,
) (generateddb.Reminder, error) {
	r.scheduleCalled = true
	return generateddb.Reminder{
		ID:            integrationReminderID,
		UserID:        arg.UserID,
		TaskID:        arg.TaskID,
		ApplicationID: arg.ApplicationID,
		RemindAt:      arg.RemindAt,
		DeliverAfter:  arg.DeliverAfter,
		Channel:       "in_app",
		Status:        "pending",
	}, nil
}

func (r *integrationReminderRepository) GetReminderByID(
	_ context.Context,
	arg generateddb.GetReminderByIDParams,
) (generateddb.Reminder, error) {
	return generateddb.Reminder{
		ID:           arg.ID,
		UserID:       arg.UserID,
		RemindAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
		DeliverAfter: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Channel:      "in_app",
		Status:       "sent",
	}, nil
}

func (r *integrationReminderRepository) ListReminders(
	_ context.Context,
	arg generateddb.ListRemindersParams,
) ([]generateddb.Reminder, error) {
	r.listCalled = true
	r.listUserID = arg.UserID
	return []generateddb.Reminder{}, nil
}

func (r *integrationReminderRepository) CountReminders(
	_ context.Context,
	arg generateddb.CountRemindersParams,
) (int64, error) {
	return 0, nil
}

func (r *integrationReminderRepository) AcknowledgeReminder(
	_ context.Context,
	arg generateddb.AcknowledgeReminderParams,
) (generateddb.Reminder, error) {
	return generateddb.Reminder{
		ID:     arg.ID,
		UserID: arg.UserID,
		Status: "sent",
	}, nil
}

func (r *integrationReminderRepository) CancelReminder(
	_ context.Context,
	arg generateddb.CancelReminderParams,
) (generateddb.Reminder, error) {
	return generateddb.Reminder{
		ID:     arg.ID,
		UserID: arg.UserID,
		Status: "cancelled",
	}, nil
}

func (r *integrationReminderRepository) ClaimDueReminders(
	context.Context,
	int32,
) ([]generateddb.Reminder, error) {
	return nil, nil
}

func (r *integrationReminderRepository) MarkReminderSent(
	context.Context,
	pgtype.UUID,
) (int64, error) {
	return 1, nil
}

func (r *integrationReminderRepository) MarkReminderFailed(
	_ context.Context,
	arg generateddb.MarkReminderFailedParams,
) (generateddb.Reminder, error) {
	return generateddb.Reminder{ID: arg.ID, Status: "pending"}, nil
}

func (r *integrationReminderRepository) RecoverStuckReminders(
	context.Context,
) (int64, error) {
	return 0, nil
}

func (r *integrationReminderRepository) GetReminderQueueStats(
	context.Context,
) (generateddb.GetReminderQueueStatsRow, error) {
	return generateddb.GetReminderQueueStatsRow{}, nil
}

func (r *integrationReminderRepository) GetUserByID(
	_ context.Context,
	id pgtype.UUID,
) (generateddb.User, error) {
	return generateddb.User{ID: id, EmailReminders: false}, nil
}

type integrationActivityRepository struct {
	listCalled   bool
	listUserID   pgtype.UUID
	createCalled bool

	getCalled bool
	getID     pgtype.UUID
	getUserID pgtype.UUID
}

type integrationProjectRepository struct {
	listCalled   bool
	listUserID   pgtype.UUID
	createCalled bool
	createUserID pgtype.UUID

	getCalled bool
	getID     pgtype.UUID
	getUserID pgtype.UUID

	updateCalled  bool
	updateID      pgtype.UUID
	updateUserID  pgtype.UUID
	updateVersion int32

	archiveCalled bool
	archiveID     pgtype.UUID
	archiveUserID pgtype.UUID
}

func (r *integrationProjectRepository) CreateProject(
	_ context.Context,
	arg generateddb.CreateProjectParams,
) (generateddb.Project, error) {
	r.createCalled = true
	r.createUserID = arg.UserID

	status := "active"
	if arg.Status != nil {
		status = *arg.Status
	}

	return generateddb.Project{
		ID:      integrationProjectID,
		UserID:  arg.UserID,
		Name:    arg.Name,
		Status:  status,
		Tags:    []string{},
		Version: 1,
	}, nil
}

func (r *integrationProjectRepository) GetProjectByID(
	_ context.Context,
	arg generateddb.GetProjectByIDParams,
) (generateddb.Project, error) {
	r.getCalled = true
	r.getID = arg.ID
	r.getUserID = arg.UserID

	return generateddb.Project{
		ID:      arg.ID,
		UserID:  arg.UserID,
		Name:    "Integration project",
		Status:  "active",
		Tags:    []string{},
		Version: 1,
	}, nil
}

func (r *integrationProjectRepository) ListProjects(
	_ context.Context,
	arg generateddb.ListProjectsParams,
) ([]generateddb.Project, error) {
	r.listCalled = true
	r.listUserID = arg.UserID

	return []generateddb.Project{}, nil
}

func (r *integrationProjectRepository) CountProjects(
	_ context.Context,
	arg generateddb.CountProjectsParams,
) (int64, error) {
	return 0, nil
}

func (r *integrationProjectRepository) UpdateProject(
	_ context.Context,
	arg generateddb.UpdateProjectParams,
) (generateddb.Project, error) {
	r.updateCalled = true
	r.updateID = arg.ID
	r.updateUserID = arg.UserID
	r.updateVersion = arg.Version

	return generateddb.Project{
		ID:      arg.ID,
		UserID:  arg.UserID,
		Name:    arg.Name,
		Status:  arg.Status,
		Tags:    []string{},
		Version: arg.Version + 1,
	}, nil
}

func (r *integrationProjectRepository) ArchiveProject(
	_ context.Context,
	arg generateddb.ArchiveProjectParams,
) (int64, error) {
	r.archiveCalled = true
	r.archiveID = arg.ID
	r.archiveUserID = arg.UserID

	return 1, nil
}

func (r *integrationActivityRepository) CreateActivity(
	context.Context,
	generateddb.CreateActivityParams,
) (generateddb.Activity, error) {
	r.createCalled = true
	return generateddb.Activity{}, nil
}

func (r *integrationActivityRepository) CountActivities(
	_ context.Context,
	arg generateddb.CountActivitiesParams,
) (int64, error) {
	return 0, nil
}

func (r *integrationActivityRepository) GetActivityByID(
	_ context.Context,
	arg generateddb.GetActivityByIDParams,
) (generateddb.Activity, error) {
	r.getCalled = true
	r.getID = arg.ID
	r.getUserID = arg.UserID

	return generateddb.Activity{
		ID:           arg.ID,
		UserID:       arg.UserID,
		Title:        "Integration test activity",
		ActivityType: "learning",
		Source:       "manual",
		Tags:         []string{},
	}, nil
}

func (r *integrationActivityRepository) ListActivities(
	_ context.Context,
	arg generateddb.ListActivitiesParams,
) ([]generateddb.Activity, error) {
	r.listCalled = true
	r.listUserID = arg.UserID
	return []generateddb.Activity{}, nil
}

// -----------------------------------------------------------------------------
// Router test setup
// -----------------------------------------------------------------------------

type integrationTestEnvironment struct {
	router             http.Handler
	sessionRepo        *integrationSessionRepository
	accessTokenRepo    *integrationAccessTokenRepository
	applicationRepo    *integrationApplicationRepository
	taskRepo           *integrationTaskRepository
	activityRepo       *integrationActivityRepository
	reminderRepo       *integrationReminderRepository
	projectRepo        *integrationProjectRepository
	companyRepo        *integrationCompanyRepository
	idempotencyStore   *integrationIdempotencyStore
	idempotencyService *idempotency.Service
}

func newIntegrationTestEnvironment(
	t *testing.T,
	scopes []string,
) *integrationTestEnvironment {
	t.Helper()

	projectRepo := &integrationProjectRepository{}
	projectService := tracker.NewProjectService(projectRepo)
	projectHandler := tracker.NewProjectHandler(projectService)

	companyRepo := &integrationCompanyRepository{}
	companyService := tracker.NewCompanyService(companyRepo)
	companyHandler := tracker.NewCompanyHandler(companyService)

	idempotencyStore := &integrationIdempotencyStore{}
	idempotencyService := idempotency.NewService(idempotencyStore)

	sessionRepo := &integrationSessionRepository{
		expectedHash: auth.HashSessionToken(integrationSessionToken),
		session: generateddb.Session{
			ID:     integrationSessionID,
			UserID: integrationUserID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	accessTokenHash, err := auth.HashAccessToken(integrationAccessToken)
	if err != nil {
		t.Fatalf("hash integration access token: %v", err)
	}

	accessTokenRepo := &integrationAccessTokenRepository{
		expectedHash: accessTokenHash,
		token: generateddb.AccessToken{
			ID:     integrationAccessTokenID,
			UserID: integrationUserID,
			Scopes: scopes,
		},
	}

	applicationRepo := &integrationApplicationRepository{}
	taskRepo := &integrationTaskRepository{}
	activityRepo := &integrationActivityRepository{}
	reminderRepo := &integrationReminderRepository{}

	sessionService := auth.NewSessionService(sessionRepo)
	accessTokenService := auth.NewAccessTokenService(accessTokenRepo)
	authService := auth.NewService(&integrationUserRepository{})

	authHandler := auth.NewHandler(
		authService,
		sessionService,
		accessTokenService,
		false,
	)

	applicationService := tracker.NewApplicationService(applicationRepo)
	taskService := tracker.NewTaskService(taskRepo)
	activityService := tracker.NewActivityService(activityRepo)

	insightsService := tracker.NewInsightsService(&integrationInsightsRepository{})

	trackerHandler := tracker.NewHandler(
		applicationService,
		taskService,
		activityService,
	)
	trackerHandler.WithInsights(insightsService)
	reminderService := tracker.NewReminderService(reminderRepo)
	reminderHandler := tracker.NewReminderHandler(reminderService)

	loginLimiter := ratelimit.NewLimiter(100, time.Minute)

	router := newRouter(
		&APIServer{},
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

	return &integrationTestEnvironment{
		router:             router,
		sessionRepo:        sessionRepo,
		accessTokenRepo:    accessTokenRepo,
		applicationRepo:    applicationRepo,
		taskRepo:           taskRepo,
		activityRepo:       activityRepo,
		reminderRepo:       reminderRepo,
		projectRepo:        projectRepo,
		companyRepo:        companyRepo,
		idempotencyStore:   idempotencyStore,
		idempotencyService: idempotencyService,
	}
}

func performIntegrationRequest(
	router http.Handler,
	method string,
	path string,
	sessionToken string,
	accessToken string,
	body string,
) *httptest.ResponseRecorder {
	return performIntegrationRequestWithHeaders(
		router,
		method,
		path,
		sessionToken,
		accessToken,
		body,
		nil,
	)
}

func performIntegrationRequestWithHeaders(
	router http.Handler,
	method string,
	path string,
	sessionToken string,
	accessToken string,
	body string,
	headers map[string]string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	)

	if sessionToken != "" {
		request.AddCookie(&http.Cookie{
			Name:  "session",
			Value: sessionToken,
		})
	}

	if accessToken != "" {
		request.Header.Set(
			"Authorization",
			"Bearer "+accessToken,
		)
	}

	for name, value := range headers {
		request.Header.Set(name, value)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	return response
}

// -----------------------------------------------------------------------------
// Router integration tests
// -----------------------------------------------------------------------------

func TestRouterApplicationsRequiresAuthentication(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		"",
		"",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusUnauthorized,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.listCalled {
		t.Fatal("application repository should not be called")
	}
}

func TestRouterApplicationsAcceptsValidSession(t *testing.T) {
	env := newIntegrationTestEnvironment(t, nil)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.listCalled {
		t.Fatal("expected application repository to be called")
	}

	if env.applicationRepo.listUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach application repository")
	}

	if env.sessionRepo.lastUsedCalls != 1 {
		t.Fatalf(
			"expected session last-used update once, got %d",
			env.sessionRepo.lastUsedCalls,
		)
	}
}

func TestRouterApplicationsAcceptsScopedAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.listCalled {
		t.Fatal("expected application repository to be called")
	}

	if env.applicationRepo.listUserID != integrationUserID {
		t.Fatal("expected access-token user ID to reach application repository")
	}

	if env.accessTokenRepo.lastUsedCalls != 1 {
		t.Fatalf(
			"expected access token last-used update once, got %d",
			env.accessTokenRepo.lastUsedCalls,
		)
	}
}

func TestRouterRejectsAccessTokenWithoutRequiredScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.listCalled {
		t.Fatal("application repository should not be called without the required scope")
	}
}

func TestRouterRejectsWriteWithReadOnlyAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/applications",
		"",
		integrationAccessToken,
		`{"role_title":"Backend Developer"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.createCalled {
		t.Fatal("application should not be created without the write scope")
	}
}

func TestRouterGetApplicationAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.getCalled {
		t.Fatal("expected application repository to be called")
	}

	if env.applicationRepo.getID != integrationApplicationID {
		t.Fatal("expected application ID to reach repository")
	}

	if env.applicationRepo.getUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}

	if !env.applicationRepo.listEventsCalled {
		t.Fatal("expected application events to be listed")
	}

	if env.applicationRepo.listEventsID != integrationApplicationID {
		t.Fatal("expected application events to be scoped to the application")
	}
}

func TestRouterGetApplicationRejectsMissingReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.getCalled {
		t.Fatal("application repository should not be called without read scope")
	}
}

func TestRouterUpdateApplicationAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:write"},
	)

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodPatch,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		`{"role_title":"Backend Developer","status":"preparing","priority":"high"}`,
		map[string]string{
			"If-Match": `"1"`,
		},
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.updateCalled {
		t.Fatal("expected application repository to be called")
	}

	if env.applicationRepo.updateID != integrationApplicationID {
		t.Fatal("expected application ID to reach repository")
	}

	if env.applicationRepo.updateUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}

	if env.applicationRepo.updateVersion != 1 {
		t.Fatalf(
			"expected version 1 to reach repository, got %d",
			env.applicationRepo.updateVersion,
		)
	}
}

func TestRouterUpdateApplicationRequiresIfMatch(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPatch,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		`{"role_title":"Backend Developer"}`,
	)

	if response.Code != http.StatusPreconditionRequired {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusPreconditionRequired,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.updateCalled {
		t.Fatal("application should not be updated without If-Match")
	}
}

func TestRouterUpdateApplicationStaleVersionReturnsPreconditionFailed(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:write"},
	)

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodPatch,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		`{"role_title":"Backend Developer"}`,
		map[string]string{
			"If-Match": `"2"`,
		},
	)

	if response.Code != http.StatusPreconditionFailed {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusPreconditionFailed,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.updateCalled {
		t.Fatal("application should not be updated for a stale version")
	}
}

func TestRouterUpdateApplicationRejectsMissingWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPatch,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		`{"role_title":"Backend Developer","status":"preparing","priority":"high"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.updateCalled {
		t.Fatal("application should not be updated without write scope")
	}
}

func TestRouterArchiveApplicationAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodDelete,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusNoContent,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.archiveCalled {
		t.Fatal("expected application repository to be called")
	}

	if env.applicationRepo.archiveID != integrationApplicationID {
		t.Fatal("expected application ID to reach repository")
	}

	if env.applicationRepo.archiveUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}
}

func TestRouterArchiveApplicationRejectsMissingWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodDelete,
		"/api/v1/applications/"+integrationApplicationID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.archiveCalled {
		t.Fatal("application should not be archived without write scope")
	}
}

func TestRouterInvalidAccessTokenDoesNotFallbackToSession(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		integrationSessionToken,
		"invalid-access-token",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusUnauthorized,
			response.Code,
			response.Body.String(),
		)
	}

	if env.sessionRepo.lastUsedCalls != 0 {
		t.Fatal("session authentication must not be attempted after an invalid bearer token")
	}

	if env.applicationRepo.listCalled {
		t.Fatal("application repository should not be called")
	}
}

func TestRouterMeRequiresProfileScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"profile:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/me",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !strings.Contains(response.Body.String(), integrationUserID.String()) {
		t.Fatalf(
			"expected response to contain authenticated user ID, got %s",
			response.Body.String(),
		)
	}
}

func TestRouterMeAllowsSessionAuthentication(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"profile:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/me",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !strings.Contains(response.Body.String(), `"reminder_offsets_minutes"`) {
		t.Fatalf(
			"expected profile settings in response, got %s",
			response.Body.String(),
		)
	}
}

func TestRouterMePatchRequiresProfileWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"profile:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPatch,
		"/api/v1/me",
		"",
		integrationAccessToken,
		`{"timezone":"Europe/London"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterMePatchUpdatesProfile(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"profile:read", "profile:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPatch,
		"/api/v1/me",
		"",
		integrationAccessToken,
		`{
			"display_name": "Updated User",
			"email_reminders": true,
			"reminder_offsets_minutes": [1440, 10080, 2880]
		}`,
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	for _, expected := range []string{
		`"display_name":"Updated User"`,
		`"email_reminders":true`,
		`"reminder_offsets_minutes":[10080,2880,1440]`,
	} {
		if !strings.Contains(response.Body.String(), expected) {
			t.Fatalf("expected %s in response, got %s", expected, response.Body.String())
		}
	}
}

// -----------------------------------------------------------------------------
// Task route integration tests
// -----------------------------------------------------------------------------

func TestRouterTasksAcceptsScopedAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/tasks",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.taskRepo.listCalled {
		t.Fatal("expected task repository to be called")
	}

	if env.taskRepo.listUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach task repository")
	}
}

func TestRouterTasksRejectsMissingReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/tasks",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.taskRepo.listCalled {
		t.Fatal("task repository should not be called without tasks:read")
	}
}

func TestRouterTasksAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/tasks",
		"",
		integrationAccessToken,
		`{"title":"Integration test task"}`,
	)

	if response.Code < 200 || response.Code >= 300 {
		t.Fatalf(
			"expected successful response, got %d: %s",
			response.Code,
			response.Body.String(),
		)
	}

	if !env.taskRepo.createCalled {
		t.Fatal("expected task repository to create the task")
	}
}

func TestRouterTasksRejectsWriteWithReadOnlyScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/tasks",
		"",
		integrationAccessToken,
		`{"title":"Integration test task"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.taskRepo.createCalled {
		t.Fatal("task should not be created without tasks:write")
	}
}

func TestRouterGetTaskAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/tasks/"+integrationTaskID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.taskRepo.getCalled {
		t.Fatal("expected task repository to be called")
	}

	if env.taskRepo.getID != integrationTaskID {
		t.Fatal("expected task ID to reach repository")
	}

	if env.taskRepo.getUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}
}

func TestRouterGetTaskRejectsMissingReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/tasks/"+integrationTaskID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.taskRepo.getCalled {
		t.Fatal("task repository should not be called without tasks:read")
	}
}

func TestRouterUpdateTaskAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:write"},
	)

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodPatch,
		"/api/v1/tasks/"+integrationTaskID.String(),
		"",
		integrationAccessToken,
		`{"title":"Updated task","status":"in_progress","priority":"high"}`,
		map[string]string{
			"If-Match": `"1"`,
		},
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.taskRepo.updateCalled {
		t.Fatal("expected task repository to be called")
	}

	if env.taskRepo.updateID != integrationTaskID {
		t.Fatal("expected task ID to reach repository")
	}

	if env.taskRepo.updateUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}

	if env.taskRepo.updateVersion != 1 {
		t.Fatalf(
			"expected version 1 to reach repository, got %d",
			env.taskRepo.updateVersion,
		)
	}
}

func TestRouterUpdateTaskRejectsMissingWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPatch,
		"/api/v1/tasks/"+integrationTaskID.String(),
		"",
		integrationAccessToken,
		`{"title":"Updated task","status":"in_progress","priority":"high"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.taskRepo.updateCalled {
		t.Fatal("task should not be updated without tasks:write")
	}
}

func TestRouterArchiveTaskAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodDelete,
		"/api/v1/tasks/"+integrationTaskID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusNoContent,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.taskRepo.archiveCalled {
		t.Fatal("expected task repository to be called")
	}

	if env.taskRepo.archiveID != integrationTaskID {
		t.Fatal("expected task ID to reach repository")
	}

	if env.taskRepo.archiveUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}
}

func TestRouterArchiveTaskRejectsMissingWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodDelete,
		"/api/v1/tasks/"+integrationTaskID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.taskRepo.archiveCalled {
		t.Fatal("task should not be archived without tasks:write")
	}
}

// -----------------------------------------------------------------------------
// Activity route integration tests
// -----------------------------------------------------------------------------

func TestRouterActivitiesAcceptsScopedAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"activities:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/activities",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.activityRepo.listCalled {
		t.Fatal("expected activity repository to be called")
	}

	if env.activityRepo.listUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach activity repository")
	}
}

func TestRouterActivitiesRejectsMissingReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/activities",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.activityRepo.listCalled {
		t.Fatal("activity repository should not be called without activities:read")
	}
}

func TestRouterActivitiesAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"activities:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/activities",
		"",
		integrationAccessToken,
		`{"title":"Integration test activity"}`,
	)

	if response.Code < 200 || response.Code >= 300 {
		t.Fatalf(
			"expected successful response, got %d: %s",
			response.Code,
			response.Body.String(),
		)
	}

	if !env.activityRepo.createCalled {
		t.Fatal("expected activity repository to create the activity")
	}
}

func TestRouterActivitiesRejectsWriteWithReadOnlyScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"activities:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/activities",
		"",
		integrationAccessToken,
		`{"title":"Integration test activity"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.activityRepo.createCalled {
		t.Fatal("activity should not be created without activities:write")
	}
}

func TestRouterGetActivityAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"activities:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/activities/"+integrationActivityID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.activityRepo.getCalled {
		t.Fatal("expected activity repository to be called")
	}

	if env.activityRepo.getID != integrationActivityID {
		t.Fatal("expected activity ID to reach repository")
	}

	if env.activityRepo.getUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}
}

func TestRouterGetActivityRejectsMissingReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"activities:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/activities/"+integrationActivityID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.activityRepo.getCalled {
		t.Fatal("activity repository should not be called without activities:read")
	}
}

func TestRouterListRemindersAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"reminders:read"})

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/reminders",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.reminderRepo.listCalled {
		t.Fatal("expected reminder repository to be called")
	}

	if env.reminderRepo.listUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}
}

func TestRouterListRemindersRejectsMissingReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"reminders:write"})

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/reminders",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.reminderRepo.listCalled {
		t.Fatal("reminder repository should not be called without reminders:read")
	}
}

func TestRouterScheduleApplicationReminderAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"reminders:write"})

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/applications/"+integrationApplicationID.String()+"/reminders",
		"",
		integrationAccessToken,
		`{"remind_at":"2030-01-02T03:04:05Z"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.reminderRepo.scheduleCalled {
		t.Fatal("expected reminder repository to be called")
	}
}

func TestRouterScheduleApplicationReminderRejectsMissingWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"reminders:read"})

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/applications/"+integrationApplicationID.String()+"/reminders",
		"",
		integrationAccessToken,
		`{"remind_at":"2030-01-02T03:04:05Z"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.reminderRepo.scheduleCalled {
		t.Fatal("reminder should not be scheduled without reminders:write")
	}
}

func TestRouterCancelReminderAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"reminders:write"})

	response := performIntegrationRequest(
		env.router,
		http.MethodDelete,
		"/api/v1/reminders/"+integrationReminderID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusNoContent,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterProjectsRequiresAuthentication(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"projects:read"})

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/projects",
		"",
		"",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusUnauthorized,
			response.Code,
			response.Body.String(),
		)
	}

	if env.projectRepo.listCalled {
		t.Fatal("project repository should not be called")
	}
}

func TestRouterProjectsAcceptsValidSession(t *testing.T) {
	env := newIntegrationTestEnvironment(t, nil)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/projects",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.projectRepo.listCalled {
		t.Fatal("expected project repository to be called")
	}

	if env.projectRepo.listUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach project repository")
	}
}

func TestRouterProjectsAcceptsScopedAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"projects:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/projects",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.projectRepo.listCalled {
		t.Fatal("expected project repository to be called")
	}

	if env.projectRepo.listUserID != integrationUserID {
		t.Fatal("expected access-token user ID to reach project repository")
	}
}

func TestRouterProjectsRejectsInsufficientAccessTokenScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"projects:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/projects",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.projectRepo.listCalled {
		t.Fatal("project repository should not be called without read scope")
	}
}

func TestRouterProjectsWriteRequiresWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"projects:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/projects",
		"",
		integrationAccessToken,
		`{"name":"Integration project"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.projectRepo.createCalled {
		t.Fatal("project repository should not be called without write scope")
	}
}

func TestRouterProjectsWriteAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"projects:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/projects",
		"",
		integrationAccessToken,
		`{"name":"Integration project"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.projectRepo.createCalled {
		t.Fatal("expected project repository to be called")
	}

	if env.projectRepo.createUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach project repository")
	}
}

func TestRouterCompaniesRequiresAuthentication(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"companies:read"})

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/companies",
		"",
		"",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusUnauthorized,
			response.Code,
			response.Body.String(),
		)
	}

	if env.companyRepo.listCalled {
		t.Fatal("company repository should not be called")
	}
}

func TestRouterCompaniesAcceptsValidSession(t *testing.T) {
	env := newIntegrationTestEnvironment(t, nil)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/companies",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.companyRepo.listCalled {
		t.Fatal("expected company repository to be called")
	}

	if env.companyRepo.listUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach company repository")
	}
}

func TestRouterCompaniesAcceptsScopedAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/companies",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.companyRepo.listCalled {
		t.Fatal("expected company repository to be called")
	}

	if env.companyRepo.listUserID != integrationUserID {
		t.Fatal("expected access-token user ID to reach company repository")
	}
}

func TestRouterCompaniesRejectsInsufficientAccessTokenScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/companies",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.companyRepo.listCalled {
		t.Fatal("company repository should not be called without read scope")
	}
}

func TestRouterGetCompanyAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/companies/"+integrationCompanyID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.companyRepo.getCalled {
		t.Fatal("expected company repository to be called")
	}

	if env.companyRepo.getID != integrationCompanyID {
		t.Fatal("expected company ID to reach repository")
	}

	if env.companyRepo.getUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}
}

func TestRouterCompaniesWriteRequiresWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/companies",
		"",
		integrationAccessToken,
		`{"name":"Integration company"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.companyRepo.createCalled {
		t.Fatal("company repository should not be called without write scope")
	}
}

func TestRouterCompaniesWriteAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/companies",
		"",
		integrationAccessToken,
		`{"name":"Integration company","watch_status":"interested"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.companyRepo.createCalled {
		t.Fatal("expected company repository to be called")
	}

	if env.companyRepo.createUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach company repository")
	}
}

func TestRouterUpdateCompanyAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:write"},
	)

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodPatch,
		"/api/v1/companies/"+integrationCompanyID.String(),
		"",
		integrationAccessToken,
		`{"watch_status":"interested"}`,
		map[string]string{"If-Match": `"1"`},
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.companyRepo.updateCalled {
		t.Fatal("expected company repository to be updated")
	}

	if env.companyRepo.updateVersion != 1 {
		t.Fatalf("expected version 1 to reach repository, got %d", env.companyRepo.updateVersion)
	}
}

func TestRouterUpdateCompanyRequiresIfMatch(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPatch,
		"/api/v1/companies/"+integrationCompanyID.String(),
		"",
		integrationAccessToken,
		`{"watch_status":"interested"}`,
	)

	if response.Code != http.StatusPreconditionRequired {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusPreconditionRequired,
			response.Code,
			response.Body.String(),
		)
	}

	if env.companyRepo.updateCalled {
		t.Fatal("company should not be updated without If-Match")
	}
}

func TestRouterArchiveCompanyAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"companies:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodDelete,
		"/api/v1/companies/"+integrationCompanyID.String(),
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusNoContent,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.companyRepo.archiveCalled {
		t.Fatal("expected company repository to be archived")
	}

	if env.companyRepo.archiveID != integrationCompanyID || env.companyRepo.archiveUserID != integrationUserID {
		t.Fatal("expected company ID and authenticated user ID to reach repository")
	}
}

func TestRouterCreateApplicationEventAcceptsWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:write"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/applications/"+integrationApplicationID.String()+"/events",
		"",
		integrationAccessToken,
		`{"event_type":"note_added","description":"Recruiter called"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.createEventCalled {
		t.Fatal("expected application event to be created")
	}

	if env.applicationRepo.createEventID != integrationApplicationID {
		t.Fatal("expected application ID to reach repository")
	}

	if env.applicationRepo.createEventUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach repository")
	}

	if env.applicationRepo.createEventType != "note_added" {
		t.Fatalf("unexpected event type: %q", env.applicationRepo.createEventType)
	}
}

func TestRouterCreateApplicationEventRejectsMissingWriteScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/applications/"+integrationApplicationID.String()+"/events",
		"",
		integrationAccessToken,
		`{"event_type":"note_added","description":"Recruiter called"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.createEventCalled {
		t.Fatal("application event should not be created without write scope")
	}
}

func TestRouterIdempotencyKeyCacheMissStoresResponse(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"applications:write"})

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodPost,
		"/api/v1/applications",
		integrationSessionToken,
		"",
		`{"role_title":"Backend Engineer"}`,
		map[string]string{idempotency.HeaderName: "idem-key-1"},
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.idempotencyStore.createCalled {
		t.Fatal("expected idempotency key to be stored on cache miss")
	}

	if !env.idempotencyStore.getCalled {
		t.Fatal("expected idempotency key to be checked on cache miss")
	}
}

func TestRouterIdempotencyKeyCacheHitReplaysResponse(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"applications:write"})

	// Simulate a previously stored response.
	env.idempotencyStore.hasGet = true
	env.idempotencyStore.getReturn = generateddb.IdempotencyKey{
		UserID:         integrationUserID,
		Key:            "idem-key-2",
		RequestHash:    idempotency.HashRequest(http.MethodPost, "/api/v1/applications", []byte(`{"role_title":"Backend Engineer"}`)),
		ResponseStatus: idempotency.Int32Ptr(201),
		ResponseBody:   []byte(`{"data":{"id":"cached-app","role_title":"Backend Engineer"}}`),
		CreatedAt:      pgtype.Timestamptz{},
	}

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodPost,
		"/api/v1/applications",
		integrationSessionToken,
		"",
		`{"role_title":"Backend Engineer"}`,
		map[string]string{idempotency.HeaderName: "idem-key-2"},
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			response.Code,
			response.Body.String(),
		)
	}

	if !strings.Contains(response.Body.String(), `"cached-app"`) {
		t.Fatalf("expected cached response body, got %s", response.Body.String())
	}

	if env.idempotencyStore.createCalled {
		t.Fatal("idempotency key should not be stored again on cache hit")
	}
}

func TestRouterIdempotencyKeyDifferentBodyReturnsConflict(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"applications:write"})

	env.idempotencyStore.hasGet = true
	env.idempotencyStore.getReturn = generateddb.IdempotencyKey{
		UserID:         integrationUserID,
		Key:            "idem-key-3",
		RequestHash:    "original-hash",
		ResponseStatus: idempotency.Int32Ptr(201),
		ResponseBody:   []byte(`{"data":{"id":"original"}}`),
		CreatedAt:      pgtype.Timestamptz{},
	}

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodPost,
		"/api/v1/applications",
		integrationSessionToken,
		"",
		`{"role_title":"Different Role"}`,
		map[string]string{idempotency.HeaderName: "idem-key-3"},
	)

	if response.Code != http.StatusConflict {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusConflict,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterIdempotencyKeyIgnoredForGet(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"applications:read"})

	response := performIntegrationRequestWithHeaders(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		integrationSessionToken,
		"",
		"",
		map[string]string{idempotency.HeaderName: "idem-key-get"},
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if env.idempotencyStore.getCalled || env.idempotencyStore.createCalled {
		t.Fatal("idempotency store should not be called for GET requests")
	}
}

func TestRouterIdempotencyKeyNoKeyPassesThrough(t *testing.T) {
	env := newIntegrationTestEnvironment(t, []string{"applications:write"})

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/applications",
		integrationSessionToken,
		"",
		`{"role_title":"Backend Engineer"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			response.Code,
			response.Body.String(),
		)
	}

	if env.idempotencyStore.getCalled || env.idempotencyStore.createCalled {
		t.Fatal("idempotency store should not be called without a key")
	}
}

func TestRouterInsightsFunnelAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"insights:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/insights/funnel",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterInsightsFunnelRejectsMissingReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/insights/funnel",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterInsightsHeatmapAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"insights:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/insights/heatmap?from=2026-12-01T00:00:00Z&to=2026-12-07T23:59:59Z",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterInsightsHeatmapRejectsInvalidFrom(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"insights:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/insights/heatmap?from=bad&to=2026-12-07T23:59:59Z",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusBadRequest,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterInsightsTimeInStageAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"insights:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/insights/time-in-stage",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestRouterInsightsStreaksAcceptsReadScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"insights:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/insights/streaks",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}
}

func strPtr(s string) *string {
	return &s
}
