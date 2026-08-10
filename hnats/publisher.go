package hnats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.uber.org/zap"

	"github.com/stellwerk-labs/golib/hmessaging"
)

var ErrMessageExpired = errors.New("message has expired")

type Publisher struct {
	js             jetStreamPublisher
	expectedStream string
	logger         *zap.Logger
	now            func() time.Time
}

type jetStreamPublisher interface {
	PublishMsg(context.Context, *nats.Msg, ...jetstream.PublishOpt) (*jetstream.PubAck, error)
}

func NewPublisher(js jetStreamPublisher, expectedStream string, logger *zap.Logger) *Publisher {
	return &Publisher{js: js, expectedStream: expectedStream, logger: logger, now: time.Now}
}

func (p *Publisher) Publish(ctx context.Context, message hmessaging.Message) error {
	if err := message.Validate(); err != nil {
		return fmt.Errorf("validate NATS message: %w", err)
	}
	remaining, expired := hmessaging.ExpirationDuration(message, p.now())
	if expired {
		return fmt.Errorf("%w: %s", ErrMessageExpired, message.ID)
	}

	header := hmessaging.InjectTrace(ctx, p.logger, message.Header)
	if !message.CreatedAt.IsZero() {
		header.Set(hmessaging.HeaderCreatedAt, message.CreatedAt.UTC().Format(time.RFC3339Nano))
	}
	if !message.ExpiresAt.IsZero() {
		header.Set(hmessaging.HeaderExpiresAt, message.ExpiresAt.UTC().Format(time.RFC3339Nano))
	}
	natsMessage := nats.NewMsg(message.Subject)
	natsMessage.Data = message.Data
	for key, values := range header {
		for _, value := range values {
			natsMessage.Header.Add(key, value)
		}
	}
	options := []jetstream.PublishOpt{jetstream.WithMsgID(message.ID)}
	if p.expectedStream != "" {
		options = append(options, jetstream.WithExpectStream(p.expectedStream))
	}
	if remaining > 0 {
		options = append(options, jetstream.WithMsgTTL(remaining))
	}
	ack, err := p.js.PublishMsg(ctx, natsMessage, options...)
	if err != nil {
		return fmt.Errorf("publish message %q to %q: %w", message.ID, message.Subject, err)
	}
	if ack == nil || ack.Stream == "" {
		return fmt.Errorf("publish message %q: JetStream returned an empty acknowledgement", message.ID)
	}
	if p.expectedStream != "" && ack.Stream != p.expectedStream {
		return fmt.Errorf("publish message %q: expected stream %q, got %q", message.ID, p.expectedStream, ack.Stream)
	}
	return nil
}

var _ hmessaging.Publisher = (*Publisher)(nil)
