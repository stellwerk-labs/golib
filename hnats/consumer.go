package hnats

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"go.uber.org/zap"

	"github.com/stellwerk-labs/golib/hmessaging"
)

const (
	headerOriginalSubject = "Po-Original-Subject"
	headerFailure         = "Po-Failure"
	headerAttempts        = "Po-Delivery-Attempts"
)

type ProcessingConfig struct {
	MaxDeliveries int
	RetryBackOff  []time.Duration
	DLQPublisher  hmessaging.Publisher
	Logger        *zap.Logger
}

type Consumer struct {
	consumer jetStreamConsumer
	handler  hmessaging.Handler
	config   ProcessingConfig

	mu      sync.Mutex
	running jetstream.ConsumeContext
}

type jetStreamConsumer interface {
	Consume(jetstream.MessageHandler, ...jetstream.PullConsumeOpt) (jetstream.ConsumeContext, error)
}

func NewConsumer(consumer jetStreamConsumer, handler hmessaging.Handler, config ProcessingConfig) (*Consumer, error) {
	if consumer == nil || handler == nil {
		return nil, fmt.Errorf("consumer and handler must not be nil")
	}
	if config.MaxDeliveries < 1 {
		config.MaxDeliveries = 10
	}
	if len(config.RetryBackOff) == 0 {
		config.RetryBackOff = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, time.Hour}
	}
	return &Consumer{consumer: consumer, handler: handler, config: config}, nil
}

func (c *Consumer) Run(ctx context.Context) error {
	consumeContext, err := c.consumer.Consume(func(message jetstream.Msg) {
		c.handle(ctx, message)
	}, jetstream.ConsumeErrHandler(func(_ jetstream.ConsumeContext, consumeErr error) {
		if c.config.Logger != nil {
			c.config.Logger.Warn("NATS consumer error", zap.Error(consumeErr))
		}
	}))
	if err != nil {
		return fmt.Errorf("start NATS consumer: %w", err)
	}
	c.mu.Lock()
	c.running = consumeContext
	c.mu.Unlock()

	select {
	case <-ctx.Done():
		consumeContext.Drain()
		<-consumeContext.Closed()
		return ctx.Err()
	case <-consumeContext.Closed():
		return nil
	}
}

func (c *Consumer) Close(ctx context.Context) error {
	c.mu.Lock()
	running := c.running
	c.mu.Unlock()
	if running == nil {
		return nil
	}
	running.Drain()
	select {
	case <-running.Closed():
		return nil
	case <-ctx.Done():
		running.Stop()
		return ctx.Err()
	}
}

func (c *Consumer) handle(ctx context.Context, raw jetstream.Msg) {
	metadata, err := raw.Metadata()
	if err != nil {
		_ = raw.NakWithDelay(c.retryDelay(1))
		return
	}
	header := make(hmessaging.Header, len(raw.Headers()))
	for key, values := range raw.Headers() {
		header[key] = append([]string(nil), values...)
	}
	messageID := header.Get(hmessaging.HeaderMessageID)
	if messageID == "" {
		messageID = fmt.Sprintf("%s-%d", metadata.Stream, metadata.Sequence.Stream)
	}
	createdAt := metadata.Timestamp.UTC()
	if headerCreatedAt, parseErr := time.Parse(time.RFC3339Nano, header.Get(hmessaging.HeaderCreatedAt)); parseErr == nil {
		createdAt = headerCreatedAt.UTC()
	}
	var expiresAt time.Time
	if headerExpiresAt, parseErr := time.Parse(time.RFC3339Nano, header.Get(hmessaging.HeaderExpiresAt)); parseErr == nil {
		expiresAt = headerExpiresAt.UTC()
	}
	delivery := hmessaging.Delivery{
		Message: hmessaging.Message{
			ID:        messageID,
			Subject:   raw.Subject(),
			Data:      append([]byte(nil), raw.Data()...),
			Header:    header,
			CreatedAt: createdAt,
			ExpiresAt: expiresAt,
		},
		Attempt: metadata.NumDelivered,
	}

	handleErr := c.callHandler(ctx, delivery)
	if handleErr == nil {
		if err := raw.Ack(); err != nil {
			c.log("failed to acknowledge NATS message", delivery, err)
		}
		return
	}
	if hmessaging.IsTerminalError(handleErr) || int(delivery.Attempt) >= c.config.MaxDeliveries {
		c.deadLetterAndTerminate(context.WithoutCancel(ctx), raw, delivery, handleErr)
		return
	}
	if retry, ok := hmessaging.AsRetryError(handleErr); ok && retry.RetryDelay() > 0 {
		if err := raw.NakWithDelay(retry.RetryDelay()); err != nil {
			c.log("failed to negatively acknowledge NATS message", delivery, err)
		}
		return
	}
	if err := raw.NakWithDelay(c.retryDelay(delivery.Attempt)); err != nil {
		c.log("failed to negatively acknowledge NATS message", delivery, err)
	}
}

func (c *Consumer) callHandler(ctx context.Context, delivery hmessaging.Delivery) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic in NATS message handler: %v", recovered)
			c.log("recovered panic from NATS message handler", delivery, err)
		}
	}()
	return c.handler(ctx, delivery)
}

func (c *Consumer) deadLetterAndTerminate(ctx context.Context, raw jetstream.Msg, delivery hmessaging.Delivery, cause error) {
	if c.config.DLQPublisher == nil {
		_ = raw.NakWithDelay(c.retryDelay(delivery.Attempt))
		c.log("cannot terminate NATS message without a DLQ publisher", delivery, cause)
		return
	}
	dlqSubject, err := hmessaging.DeadLetterSubject(delivery.Subject)
	if err != nil {
		_ = raw.NakWithDelay(c.retryDelay(delivery.Attempt))
		return
	}
	header := delivery.Header.Clone()
	if header == nil {
		header = hmessaging.Header{}
	}
	header.Set(headerOriginalSubject, delivery.Subject)
	header.Set(headerFailure, truncateError(cause))
	header.Set(headerAttempts, strconv.FormatUint(delivery.Attempt, 10))
	dlq := hmessaging.Message{
		ID:        delivery.ID + ".dlq",
		Subject:   dlqSubject,
		Data:      delivery.Data,
		Header:    header,
		CreatedAt: time.Now().UTC(),
	}
	publishCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := c.config.DLQPublisher.Publish(publishCtx, dlq); err != nil {
		_ = raw.NakWithDelay(c.retryDelay(delivery.Attempt))
		c.log("failed to publish terminal NATS message to DLQ", delivery, err)
		return
	}
	if err := raw.Term(); err != nil {
		c.log("failed to terminate NATS message after DLQ publish", delivery, err)
	}
}

func (c *Consumer) retryDelay(attempt uint64) time.Duration {
	index := int(attempt)
	if index < 1 {
		index = 1
	}
	if index > len(c.config.RetryBackOff) {
		index = len(c.config.RetryBackOff)
	}
	return c.config.RetryBackOff[index-1]
}

func (c *Consumer) log(message string, delivery hmessaging.Delivery, err error) {
	if c.config.Logger != nil {
		c.config.Logger.Warn(message, zap.String("message-id", delivery.ID), zap.String("subject", delivery.Subject), zap.Uint64("attempt", delivery.Attempt), zap.Error(err))
	}
}

func truncateError(err error) string {
	if err == nil {
		return "unknown failure"
	}
	message := strings.TrimSpace(err.Error())
	if len(message) > 1024 {
		message = message[:1024]
	}
	return message
}
