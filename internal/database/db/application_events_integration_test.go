package db_test

import (
	"errors"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestApplicationEventsQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "events-owner")
	other := createDisposableUser(t, ctx, pool, queries, "events-other")

	application, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Backend Engineer",
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	events, err := queries.ListApplicationEvents(ctx, generateddb.ListApplicationEventsParams{
		ApplicationID: application.ID,
		UserID:        owner.ID,
	})
	if err != nil {
		t.Fatalf("list events after create: %v", err)
	}
	if len(events) != 1 || events[0].EventType != "created" {
		t.Fatalf("expected one created event, got %+v", events)
	}
	if events[0].ToStatus == nil || *events[0].ToStatus != "saved" {
		t.Fatalf("expected created event to record the saved status, got %v", events[0].ToStatus)
	}

	updated, err := queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		RoleTitle: application.RoleTitle,
		Status:    "interview",
		Priority:  application.Priority,
		Notes:     application.Notes,
		Tags:      application.Tags,
		Metadata:  application.Metadata,
		ID:        application.ID,
		UserID:    owner.ID,
		Version:   application.Version,
	})
	if err != nil {
		t.Fatalf("update application: %v", err)
	}

	baseTime := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	laterEvent, err := queries.CreateApplicationEvent(ctx, generateddb.CreateApplicationEventParams{
		UserID:        owner.ID,
		ApplicationID: application.ID,
		EventType:     "interview",
		Description:   strPtr("Onsite interview"),
		OccurredAt:    pgtype.Timestamptz{Time: baseTime.Add(2 * time.Hour), Valid: true},
	})
	if err != nil {
		t.Fatalf("create later manual event: %v", err)
	}

	earlierEvent, err := queries.CreateApplicationEvent(ctx, generateddb.CreateApplicationEventParams{
		UserID:        owner.ID,
		ApplicationID: application.ID,
		EventType:     "note_added",
		Description:   strPtr("Recruiter called"),
		OccurredAt:    pgtype.Timestamptz{Time: baseTime.Add(time.Hour), Valid: true},
	})
	if err != nil {
		t.Fatalf("create earlier manual event: %v", err)
	}

	events, err = queries.ListApplicationEvents(ctx, generateddb.ListApplicationEventsParams{
		ApplicationID: application.ID,
		UserID:        owner.ID,
	})
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(events) != 4 {
		t.Fatalf("expected 4 events, got %d: %+v", len(events), events)
	}

	// The two generated events share the transaction time, so only assert the
	// relative ordering of the manual events and that the status change exists.
	var statusChanged bool
	var manualOrder []string
	for _, event := range events {
		switch event.EventType {
		case "status_changed":
			statusChanged = true
			if event.FromStatus == nil || *event.FromStatus != "saved" {
				t.Fatalf("unexpected status change source: %v", event.FromStatus)
			}
			if event.ToStatus == nil || *event.ToStatus != "interview" {
				t.Fatalf("unexpected status change target: %v", event.ToStatus)
			}
		case "note_added", "interview":
			manualOrder = append(manualOrder, event.EventType)
		}
	}

	if !statusChanged {
		t.Fatal("expected a status_changed event")
	}
	if len(manualOrder) != 2 || manualOrder[0] != "note_added" || manualOrder[1] != "interview" {
		t.Fatalf("expected manual events in chronological order, got %v", manualOrder)
	}
	if earlierEvent.ID != events[2].ID || laterEvent.ID != events[3].ID {
		t.Fatalf("expected manual event IDs in chronological order")
	}

	// A different user sees no events and cannot append to the application.
	otherEvents, err := queries.ListApplicationEvents(ctx, generateddb.ListApplicationEventsParams{
		ApplicationID: application.ID,
		UserID:        other.ID,
	})
	if err != nil {
		t.Fatalf("list cross-tenant events: %v", err)
	}
	if len(otherEvents) != 0 {
		t.Fatalf("expected no cross-tenant events, got %v", otherEvents)
	}

	_, err = queries.CreateApplicationEvent(ctx, generateddb.CreateApplicationEventParams{
		UserID:        other.ID,
		ApplicationID: application.ID,
		EventType:     "note_added",
		Description:   strPtr("Cross-tenant event"),
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for cross-tenant event creation, got %v", err)
	}

	// Only the owner's events exist after the rejected write.
	events, err = queries.ListApplicationEvents(ctx, generateddb.ListApplicationEventsParams{
		ApplicationID: application.ID,
		UserID:        owner.ID,
	})
	if err != nil {
		t.Fatalf("list events after rejected write: %v", err)
	}
	if len(events) != 4 {
		t.Fatalf("expected rejected write to leave 4 events, got %d", len(events))
	}

	if updated.ID != application.ID {
		t.Fatalf("unexpected updated application: %v", updated.ID)
	}
}
