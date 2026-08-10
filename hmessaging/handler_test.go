package hmessaging

import (
	"errors"
	"testing"
	"time"
)

func TestRetryAndTerminalErrors(t *testing.T) {
	cause := errors.New("temporary")
	retry := NewRetryErrorWithDelay(cause, 3*time.Second)
	got, ok := AsRetryError(retry)
	if !ok || got.RetryDelay() != 3*time.Second || !errors.Is(retry, cause) {
		t.Fatalf("retry contract not preserved: %#v, %v", got, retry)
	}
	terminal := NewTerminalError(cause)
	if !IsTerminalError(terminal) || !errors.Is(terminal, cause) {
		t.Fatalf("terminal contract not preserved: %v", terminal)
	}
}

func TestNegativeRetryDelayPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRetryErrorWithDelay() did not panic")
		}
	}()
	_ = NewRetryErrorWithDelay(nil, -time.Second)
}
