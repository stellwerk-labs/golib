package reliableoutbox

import (
	"context"
	"slices"
	"sync"
	"time"
)

type InMemoryStorage[M PendingMessage] struct {
	mu       sync.Mutex
	messages []M
	errors   []error
}

func (s *InMemoryStorage[M]) Put(messages []M) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = append(s.messages, messages...)
}

func (s *InMemoryStorage[M]) Complete(ctx context.Context, messageID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.errors) > 0 {
		err := s.errors[0]
		s.errors = s.errors[1:]
		return err
	}
	s.messages = slices.DeleteFunc(s.messages, func(message M) bool {
		return message.Message().ID == messageID
	})
	return nil
}

func (s *InMemoryStorage[M]) LoadPage(ctx context.Context) ([]M, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.errors) > 0 {
		err := s.errors[0]
		s.errors = s.errors[1:]
		return nil, true, err
	}
	return slices.Clone(s.messages), false, nil
}

func (s *InMemoryStorage[M]) AddError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errors = append(s.errors, err)
}

type testCallbackKey struct{}

func InstallTestCallbackOnContextWithTimeout(ctx context.Context, timeout time.Duration) (context.Context, func()) {
	done := make(chan struct{})
	return context.WithValue(ctx, testCallbackKey{}, done), func() {
		select {
		case <-done:
		case <-time.After(timeout):
			panic("timeout waiting for outbox callback")
		}
	}
}

func InstallTestCallbackOnContext(ctx context.Context) (context.Context, func()) {
	return InstallTestCallbackOnContextWithTimeout(ctx, 10*time.Second)
}

func invokeTestCallback(ctx context.Context) {
	if done, ok := ctx.Value(testCallbackKey{}).(chan struct{}); ok {
		close(done)
	}
}
