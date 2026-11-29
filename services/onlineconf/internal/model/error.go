package model

import "errors"

var (
	ErrNotAdmin        = errors.New("not admin")
	ErrNotFound        = errors.New("not found")
	ErrUserNotFound    = errors.New("user not found")
	ErrAlreadyExists   = errors.New("already exists")
	ErrVersionConflict = errors.New("version conflict")
	ErrNotAFlag        = errors.New("not a flag")
	ErrTooManyOverride = errors.New("too many overrides")
	ErrLastAdmin       = errors.New("last admin")
	ErrNotRevertible   = errors.New("history entry is not revertible")
)

// ValidationError - ошибка поля с текстом для админки
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {

	return e.Field + ": " + e.Message
}

func Invalid(field, message string) error {

	return &ValidationError{Field: field, Message: message}
}
