package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestApplicationCreateSuccess(t *testing.T) {
	var received generateddb.CreateApplicationParams

	repo := &applicationRepoMock{
		createFn: func(_ context.Context, p generateddb.CreateApplicationParams) (generateddb.Application, error) {
			received = p
			return generateddb.Application{RoleTitle: p.RoleTitle}, nil
		},
	}

	service := NewApplicationService(repo)
	result, err := service.Create(context.Background(), pgtype.UUID{Valid: true}, CreateApplicationInput{
		RoleTitle: "  Backend Engineer  ",
		WorkMode:  stringPtr(" remote "),
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.RoleTitle != "Backend Engineer" {
		t.Fatalf("unexpected role title: %q", result.RoleTitle)
	}
	if received.RoleTitle != "Backend Engineer" {
		t.Fatalf("expected trimmed role title, got %q", received.RoleTitle)
	}
	if received.WorkMode == nil || *received.WorkMode != "remote" {
		t.Fatalf("expected normalized work mode, got %v", received.WorkMode)
	}
}

func TestApplicationCreateInvalidInput(t *testing.T) {
	called := false
	repo := &applicationRepoMock{
		createFn: func(context.Context, generateddb.CreateApplicationParams) (generateddb.Application, error) {
			called = true
			return generateddb.Application{}, nil
		},
	}

	service := NewApplicationService(repo)
	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateApplicationInput{
		RoleTitle: " ",
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for invalid input")
	}
}

func TestApplicationGetNotFound(t *testing.T) {
	repo := &applicationRepoMock{
		getFn: func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{}, pgx.ErrNoRows
		},
	}

	service := NewApplicationService(repo)
	_, err := service.Get(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestApplicationListDefaultsPageLimit(t *testing.T) {
	var received generateddb.ListApplicationsParams

	repo := &applicationRepoMock{
		listFn: func(_ context.Context, p generateddb.ListApplicationsParams) ([]generateddb.Application, error) {
			received = p
			return []generateddb.Application{}, nil
		},
	}

	service := NewApplicationService(repo)
	_, err := service.List(context.Background(), pgtype.UUID{}, ListApplicationsInput{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.PageLimit != 20 {
		t.Fatalf("expected default limit 20, got %d", received.PageLimit)
	}
}

func TestApplicationUpdateNormalizesMetadataAndTags(t *testing.T) {
	var received generateddb.UpdateApplicationParams

	repo := &applicationRepoMock{
		getFn: func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{
				RoleTitle: "Existing role",
				Status:    "saved",
				Priority:  "low",
				Tags:      []string{"existing"},
				Metadata:  []byte(`{"existing":true}`),
				Version:   1,
			}, nil
		},
		updateFn: func(_ context.Context, p generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			received = p
			return generateddb.Application{RoleTitle: p.RoleTitle}, nil
		},
	}

	service := NewApplicationService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateApplicationInput{
		RoleTitle: patchValue("Backend Engineer"),
		Status:    patchValue("applied"),
		Priority:  patchValue("medium"),
		Tags:      patchValue([]string{}),
		Metadata:  patchValue(json.RawMessage{}),
		Version:   1,
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if string(received.Metadata) != "{}" {
		t.Fatalf("expected default JSON object, got %s", received.Metadata)
	}
	if received.Tags == nil {
		t.Fatal("expected non-nil tags slice")
	}
}

func TestApplicationUpdateRejectsInvalidMetadataBeforeRepositoryCall(t *testing.T) {
	called := false
	repo := &applicationRepoMock{
		updateFn: func(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			called = true
			return generateddb.Application{}, nil
		},
	}

	repo.getFn = func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
		return generateddb.Application{
			RoleTitle: "Existing role",
			Status:    "saved",
			Priority:  "low",
			Version:   1,
		}, nil
	}

	service := NewApplicationService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateApplicationInput{
		RoleTitle: patchValue("Backend Engineer"),
		Status:    patchValue("applied"),
		Priority:  patchValue("medium"),
		Metadata:  patchValue(json.RawMessage(`{invalid`)),
		Version:   1,
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for invalid metadata")
	}
}

func TestApplicationUpdateVersionConflict(t *testing.T) {
	repo := &applicationRepoMock{
		updateFn: func(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			return generateddb.Application{}, pgx.ErrNoRows
		},
		getFn: func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{RoleTitle: "Existing role"}, nil
		},
	}

	service := NewApplicationService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateApplicationInput{
		RoleTitle: patchValue("Backend Engineer"),
		Status:    patchValue("applied"),
		Priority:  patchValue("medium"),
		Version:   1,
	})

	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}
}

func TestApplicationUpdateMissingRecord(t *testing.T) {
	repo := &applicationRepoMock{
		updateFn: func(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			return generateddb.Application{}, pgx.ErrNoRows
		},
		getFn: func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{}, pgx.ErrNoRows
		},
	}

	service := NewApplicationService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateApplicationInput{
		RoleTitle: patchValue("Backend Engineer"),
		Status:    patchValue("applied"),
		Priority:  patchValue("medium"),
		Version:   1,
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestApplicationArchiveNotFound(t *testing.T) {
	repo := &applicationRepoMock{
		archiveFn: func(context.Context, generateddb.ArchiveApplicationParams) (int64, error) {
			return 0, nil
		},
	}

	service := NewApplicationService(repo)
	err := service.Archive(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func stringPtr(value string) *string {
	return &value
}

func TestApplicationCreateRejectsCompanyOwnedByAnotherUser(t *testing.T) {
	createCalled := false
	applicationRepo := &applicationRepoMock{
		createFn: func(context.Context, generateddb.CreateApplicationParams) (generateddb.Application, error) {
			createCalled = true
			return generateddb.Application{}, nil
		},
	}
	companyID := pgtype.UUID{Bytes: [16]byte{9}, Valid: true}
	companyRepo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{}, pgx.ErrNoRows
		},
	}

	service := NewApplicationService(applicationRepo, WithCompanyLookup(companyRepo))
	_, err := service.Create(context.Background(), pgtype.UUID{Valid: true}, CreateApplicationInput{
		RoleTitle: "Backend Engineer",
		CompanyID: companyID,
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a foreign company, got %v", err)
	}
	if createCalled {
		t.Fatal("application repository should not be called for a foreign company")
	}
}

func TestApplicationCreateAcceptsOwnedCompany(t *testing.T) {
	var received generateddb.CreateApplicationParams
	companyID := pgtype.UUID{Bytes: [16]byte{9}, Valid: true}

	applicationRepo := &applicationRepoMock{
		createFn: func(_ context.Context, p generateddb.CreateApplicationParams) (generateddb.Application, error) {
			received = p
			return generateddb.Application{RoleTitle: p.RoleTitle}, nil
		},
	}
	companyRepo := &companyRepoMock{
		getFn: func(_ context.Context, p generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{ID: p.ID, UserID: p.UserID}, nil
		},
	}

	service := NewApplicationService(applicationRepo, WithCompanyLookup(companyRepo))
	_, err := service.Create(context.Background(), pgtype.UUID{Valid: true}, CreateApplicationInput{
		RoleTitle: "Backend Engineer",
		CompanyID: companyID,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.CompanyID != companyID {
		t.Fatalf("expected company ID %v to reach repository, got %v", companyID, received.CompanyID)
	}
}

func TestApplicationUpdateRejectsCompanyOwnedByAnotherUser(t *testing.T) {
	updateCalled := false
	applicationID := pgtype.UUID{Bytes: [16]byte{4}, Valid: true}
	companyID := pgtype.UUID{Bytes: [16]byte{9}, Valid: true}

	applicationRepo := &applicationRepoMock{
		getFn: func(_ context.Context, p generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{
				ID:        p.ID,
				UserID:    p.UserID,
				RoleTitle: "Backend Engineer",
				Status:    "saved",
				Priority:  "medium",
				Metadata:  []byte(`{}`),
				Tags:      []string{},
				Version:   1,
			}, nil
		},
		updateFn: func(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			updateCalled = true
			return generateddb.Application{}, nil
		},
	}
	companyRepo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{}, pgx.ErrNoRows
		},
	}

	service := NewApplicationService(applicationRepo, WithCompanyLookup(companyRepo))
	_, err := service.Update(context.Background(), applicationID, pgtype.UUID{Valid: true}, UpdateApplicationInput{
		CompanyID: patchValue(companyID),
		Version:   1,
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a foreign company, got %v", err)
	}
	if updateCalled {
		t.Fatal("application repository should not be updated with a foreign company")
	}
}

func TestApplicationCreateEventValidatesInput(t *testing.T) {
	createCalled := false
	repo := &applicationRepoMock{
		createEventFn: func(context.Context, generateddb.CreateApplicationEventParams) (generateddb.ApplicationEvent, error) {
			createCalled = true
			return generateddb.ApplicationEvent{}, nil
		},
	}

	service := NewApplicationService(repo)

	_, err := service.CreateEvent(context.Background(), pgtype.UUID{Valid: true}, pgtype.UUID{Valid: true}, CreateApplicationEventInput{
		EventType:   "created",
		Description: stringPtr("should not be manual"),
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for a generated event type, got %v", err)
	}

	_, err = service.CreateEvent(context.Background(), pgtype.UUID{Valid: true}, pgtype.UUID{Valid: true}, CreateApplicationEventInput{
		EventType: "note_added",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for an empty description, got %v", err)
	}

	if createCalled {
		t.Fatal("repository should not be called for invalid event input")
	}
}

func TestApplicationCreateEventNotFound(t *testing.T) {
	repo := &applicationRepoMock{
		createEventFn: func(context.Context, generateddb.CreateApplicationEventParams) (generateddb.ApplicationEvent, error) {
			return generateddb.ApplicationEvent{}, pgx.ErrNoRows
		},
	}

	service := NewApplicationService(repo)
	_, err := service.CreateEvent(context.Background(), pgtype.UUID{Valid: true}, pgtype.UUID{Valid: true}, CreateApplicationEventInput{
		EventType:   "note_added",
		Description: stringPtr("Recruiter called"),
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestApplicationGetDetailIncludesEvents(t *testing.T) {
	applicationID := pgtype.UUID{Bytes: [16]byte{4}, Valid: true}
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	firstEventID := pgtype.UUID{Bytes: [16]byte{11}, Valid: true}
	secondEventID := pgtype.UUID{Bytes: [16]byte{12}, Valid: true}

	var received generateddb.ListApplicationEventsParams

	repo := &applicationRepoMock{
		getFn: func(_ context.Context, p generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{
				ID:        p.ID,
				UserID:    p.UserID,
				RoleTitle: "Backend Engineer",
				Status:    "interview",
				Priority:  "high",
				Metadata:  []byte(`{}`),
				Tags:      []string{},
				Version:   2,
			}, nil
		},
		listEventsFn: func(_ context.Context, p generateddb.ListApplicationEventsParams) ([]generateddb.ApplicationEvent, error) {
			received = p
			return []generateddb.ApplicationEvent{
				{ID: firstEventID, EventType: "created"},
				{ID: secondEventID, EventType: "status_changed"},
			}, nil
		},
	}

	service := NewApplicationService(repo)
	application, events, err := service.GetDetail(context.Background(), applicationID, userID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if application.ID != applicationID {
		t.Fatalf("unexpected application ID: %v", application.ID)
	}
	if len(events) != 2 || events[0].ID != firstEventID || events[1].ID != secondEventID {
		t.Fatalf("unexpected events: %+v", events)
	}
	if received.ApplicationID != applicationID || received.UserID != userID {
		t.Fatalf("unexpected event query params: %+v", received)
	}
}
