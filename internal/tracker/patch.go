package tracker

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// patchField distinguishes an omitted JSON property from an explicit null.
// The zero value means the property was absent, so PATCH handlers can merge
// only the fields the client sent.
type patchField[T any] struct {
	Present bool
	Null    bool
	Value   T
}

func (f *patchField[T]) UnmarshalJSON(data []byte) error {
	f.Present = true

	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		f.Null = true

		var zero T
		f.Value = zero

		return nil
	}

	return json.Unmarshal(data, &f.Value)
}

func (f patchField[T]) isSet() bool {
	return f.Present && !f.Null
}

func mergeString(field patchField[string], current string) string {
	if !field.Present {
		return current
	}
	if field.Null {
		return ""
	}

	return field.Value
}

func mergeOptionalString(field patchField[string], current *string) *string {
	if !field.Present {
		return current
	}
	if field.Null {
		return nil
	}

	return optionalString(&field.Value)
}

func mergeUUID(field patchField[pgtype.UUID], current pgtype.UUID) pgtype.UUID {
	if !field.Present {
		return current
	}
	if field.Null {
		return pgtype.UUID{}
	}

	return field.Value
}

func mergeTimestamp(
	field patchField[pgtype.Timestamptz],
	current pgtype.Timestamptz,
) pgtype.Timestamptz {
	if !field.Present {
		return current
	}
	if field.Null {
		return pgtype.Timestamptz{}
	}

	return field.Value
}

func mergeDate(field patchField[pgtype.Date], current pgtype.Date) pgtype.Date {
	if !field.Present {
		return current
	}
	if field.Null {
		return pgtype.Date{}
	}

	return field.Value
}

func mergeTags(field patchField[[]string], current []string) []string {
	if !field.Present {
		if current == nil {
			return []string{}
		}
		return current
	}
	if field.Null || field.Value == nil {
		return []string{}
	}

	return field.Value
}

func mergeMetadata(field patchField[json.RawMessage], current []byte) []byte {
	if !field.Present {
		return current
	}
	if field.Null {
		return []byte("{}")
	}

	return field.Value
}

func convertUUIDPatch(field patchField[string]) (patchField[pgtype.UUID], error) {
	result := patchField[pgtype.UUID]{
		Present: field.Present,
		Null:    field.Null,
	}

	if !field.isSet() {
		return result, nil
	}

	id, err := parseUUID(field.Value)
	if err != nil {
		return result, err
	}

	result.Value = id

	return result, nil
}

func convertTimestampPatch(field patchField[time.Time]) patchField[pgtype.Timestamptz] {
	result := patchField[pgtype.Timestamptz]{
		Present: field.Present,
		Null:    field.Null,
	}

	if field.isSet() {
		result.Value = pgtype.Timestamptz{Time: field.Value, Valid: true}
	}

	return result
}

func convertDatePatch(field patchField[string]) (patchField[pgtype.Date], error) {
	result := patchField[pgtype.Date]{
		Present: field.Present,
		Null:    field.Null,
	}

	if !field.isSet() {
		return result, nil
	}

	date, err := parseDate(field.Value)
	if err != nil {
		return result, err
	}

	if !date.Valid {
		result.Null = true
		return result, nil
	}

	result.Value = date

	return result, nil
}
