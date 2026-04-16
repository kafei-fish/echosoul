package errors

import (
	stderrors "errors"
	"fmt"
)

// Sentinel errors. Use errors.Is to test wrapped instances.
var (
	ErrNotFound     = stderrors.New("not found")
	ErrInvalidInput = stderrors.New("invalid input")
	ErrInternal     = stderrors.New("internal error")
)

// NotFound returns an error wrapping ErrNotFound with the given message.
func NotFound(msg string) error {
	return fmt.Errorf("%w: %s", ErrNotFound, msg)
}

// InvalidInput returns an error wrapping ErrInvalidInput with the given message.
func InvalidInput(msg string) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, msg)
}

// Internal returns an error wrapping ErrInternal with the given message.
func Internal(msg string) error {
	return fmt.Errorf("%w: %s", ErrInternal, msg)
}

// IsNotFound reports whether err (or any in its chain) is ErrNotFound.
func IsNotFound(err error) bool {
	return stderrors.Is(err, ErrNotFound)
}

// IsInvalidInput reports whether err (or any in its chain) is ErrInvalidInput.
func IsInvalidInput(err error) bool {
	return stderrors.Is(err, ErrInvalidInput)
}

// IsInternal reports whether err (or any in its chain) is ErrInternal.
func IsInternal(err error) bool {
	return stderrors.Is(err, ErrInternal)
}
