// Package reliableoutbox publishes transactionally stored messages through a
// transport-neutral durable publisher. Delivery is at least once.
package reliableoutbox

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/time/rate"

	"github.com/stellwerk-labs/golib/hmessaging"
)

type PendingMessage interface {
	Message() hmessaging.Message
}

type Store[M PendingMessage] interface {
	Complete(context.Context, string) error
	LoadPage(context.Context) ([]M, bool, error)
}

type PreparedOptimisticPublish func(context.Context, hmessaging.Publisher)

func PrepareOptimisticPublish[M PendingMessage](logger *zap.Logger, store Store[M], messages []M) PreparedOptimisticPublish {
	return func(ctx context.Context, publisher hmessaging.Publisher) {
		OptimisticPublish(ctx, logger, store, publisher, messages)
	}
}

func OptimisticPublish[M PendingMessage](ctx context.Context, logger *zap.Logger, store Store[M], publisher hmessaging.Publisher, messages []M) {
	for _, pending := range messages {
		if ctx.Err() != nil {
			break
		}
		if err := flushMessage(ctx, store, publisher, pending); err != nil && logger != nil {
			message := pending.Message()
			logger.Warn("failed to optimistically publish outbox message", zap.String("message-id", message.ID), zap.String("subject", message.Subject), zap.Error(err))
		}
	}
	invokeTestCallback(ctx)
}

var FlushMessageRateLimiter = rate.NewLimiter(rate.Limit(10), 200)

func FlushNextPage[M PendingMessage](ctx context.Context, logger *zap.Logger, store Store[M], parallelism int, publisher hmessaging.Publisher) (bool, error) {
	if parallelism < 1 {
		return true, errors.New("parallelism must be greater than zero")
	}
	page, more, err := store.LoadPage(ctx)
	if err != nil {
		return true, fmt.Errorf("load outbox page: %w", err)
	}
	if len(page) == 0 {
		return more, nil
	}

	messages := make(chan M, len(page))
	for _, message := range page {
		messages <- message
	}
	close(messages)

	var wg sync.WaitGroup
	errorsByWorker := make(chan error, parallelism)
	for range parallelism {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for message := range messages {
				if err := flushMessage(ctx, store, publisher, message); err != nil {
					errorsByWorker <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errorsByWorker)

	var flushErrors []error
	for err := range errorsByWorker {
		flushErrors = append(flushErrors, err)
	}
	if len(flushErrors) > 0 {
		if logger != nil {
			logger.Warn("failed to flush outbox page", zap.Int("failures", len(flushErrors)))
		}
		return false, errors.Join(flushErrors...)
	}
	return more, nil
}

func flushMessage[M PendingMessage](ctx context.Context, store Store[M], publisher hmessaging.Publisher, pending M) error {
	message := pending.Message()
	if err := message.Validate(); err != nil {
		return fmt.Errorf("validate outbox message: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := FlushMessageRateLimiter.Wait(waitCtx); err != nil {
		return fmt.Errorf("wait for outbox publish rate limiter: %w", err)
	}

	if err := publisher.Publish(ctx, message); err != nil {
		return fmt.Errorf("publish outbox message: %w", err)
	}
	if err := store.Complete(ctx, message.ID); err != nil {
		return fmt.Errorf("complete outbox message: %w", err)
	}
	return nil
}
