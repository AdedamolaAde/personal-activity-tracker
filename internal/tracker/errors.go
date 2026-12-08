package tracker

import "errors"

var (
	ErrInvalidInput    = errors.New("invalid tracker input")
	ErrNotFound        = errors.New("record not found")
	ErrVersionConflict = errors.New("record version conflict")
	ErrConflict        = errors.New("record already exists")
)
