package hmessaging

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type Delivery struct {
	Message
	Attempt uint64
}

type Handler func(context.Context, Delivery) error

type retryError struct {
	inner error
	delay time.Duration
}

func (e *retryError) Error() string {
	if e.inner == nil {
		return fmt.Sprintf("retry after %s", e.delay)
	}
	return fmt.Sprintf("retry after %s: %v", e.delay, e.inner)
}

func (e *retryError) Unwrap() error             { return e.inner }
func (e *retryError) RetryDelay() time.Duration { return e.delay }

type RetryError interface {
	error
	RetryDelay() time.Duration
}

func NewRetryError(err error) error { return NewRetryErrorWithDelay(err, 0) }

func NewRetryErrorWithDelay(err error, delay time.Duration) error {
	if delay < 0 {
		panic("retry delay must not be negative")
	}
	return &retryError{inner: err, delay: delay}
}

func AsRetryError(err error) (RetryError, bool) {
	var retry RetryError
	ok := errors.As(err, &retry)
	return retry, ok
}

type terminalError struct{ inner error }

func (e *terminalError) Error() string {
	if e.inner == nil {
		return "terminal message error"
	}
	return fmt.Sprintf("terminal message error: %v", e.inner)
}

func (e *terminalError) Unwrap() error { return e.inner }

func NewTerminalError(err error) error { return &terminalError{inner: err} }

func IsTerminalError(err error) bool {
	var terminal *terminalError
	return errors.As(err, &terminal)
}
