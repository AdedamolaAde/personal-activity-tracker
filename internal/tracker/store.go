package tracker

import (
	"context"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
)

// Store adapts the sqlc-generated query object to the tracker repository
// interfaces. Most generated methods already return the table models, but
// statements that combine a mutation with history inserts return a generated
// row type; this adapter converts those rows back to the table models so the
// services and HTTP DTOs keep one stable shape.
type Store struct {
	*generateddb.Queries
}

func NewStore(queries *generateddb.Queries) *Store {
	return &Store{Queries: queries}
}

func (s *Store) CreateApplication(
	ctx context.Context,
	arg generateddb.CreateApplicationParams,
) (generateddb.Application, error) {
	row, err := s.Queries.CreateApplication(ctx, arg)
	return generateddb.Application(row), err
}

func (s *Store) UpdateApplication(
	ctx context.Context,
	arg generateddb.UpdateApplicationParams,
) (generateddb.Application, error) {
	row, err := s.Queries.UpdateApplication(ctx, arg)
	return generateddb.Application(row), err
}

func (s *Store) CreateTask(
	ctx context.Context,
	arg generateddb.CreateTaskParams,
) (generateddb.Task, error) {
	row, err := s.Queries.CreateTask(ctx, arg)
	return generateddb.Task(row), err
}

func (s *Store) UpdateTask(
	ctx context.Context,
	arg generateddb.UpdateTaskParams,
) (generateddb.Task, error) {
	row, err := s.Queries.UpdateTask(ctx, arg)
	return generateddb.Task(row), err
}
