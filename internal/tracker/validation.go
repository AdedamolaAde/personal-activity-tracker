package tracker

import (
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func validateRequiredText(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%w: %s is required", ErrInvalidInput, field)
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

	return fmt.Errorf("%w: invalid %s", ErrInvalidInput, field)
}

func validatePagination(limit, offset int32) error {
	if limit < 0 || offset < 0 {
		return fmt.Errorf("%w: pagination values cannot be negative", ErrInvalidInput)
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
