package tracker

import (
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// ValidationError identifies the input field that failed validation. It wraps
// ErrInvalidInput so callers can keep using errors.Is.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrInvalidInput
}

func validateRequiredText(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return &ValidationError{
			Field:   field,
			Message: field + " is required",
		}
	}

	return nil
}

func validateOptionalEnum(field string, value *string, allowed ...string) error {
	if value == nil {
		return nil
	}

	return validateEnum(field, *value, allowed...)
}

func validateEnum(field, value string, allowed ...string) error {
	value = strings.TrimSpace(value)

	for _, candidate := range allowed {
		if value == candidate {
			return nil
		}
	}

	return &ValidationError{
		Field:   field,
		Message: "invalid " + field,
	}
}

func validatePagination(limit, offset int32) error {
	if limit < 0 || offset < 0 {
		return &ValidationError{
			Field:   "pagination",
			Message: "pagination values cannot be negative",
		}
	}

	return nil
}

func optionalUUID(value pgtype.UUID) pgtype.UUID {
	if !value.Valid {
		return pgtype.UUID{}
	}

	return value
}

func optionalTime(value time.Time) pgtype.Timestamptz {
	if value.IsZero() {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{
		Time:  value,
		Valid: true,
	}
}

func optionalString(value *string) *string {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}
