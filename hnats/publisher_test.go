package hnats

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stellwerk-labs/golib/hmessaging"
)

type recordingJetStreamPublisher struct {
	message *nats.Msg
	options []jetstream.PublishOpt
	ack     *jetstream.PubAck
	err     error
}

func (p *recordingJetStreamPublisher) PublishMsg(_ context.Context, message *nats.Msg, options ...jetstream.PublishOpt) (*jetstream.PubAck, error) {
	p.message = message
	p.options = options
	return p.ack, p.err
}

func TestPublisherRequiresMatchingJetStreamAcknowledgement(t *testing.T) {
	transport := &recordingJetStreamPublisher{ack: &jetstream.PubAck{Stream: hmessaging.EventsStreamName, Sequence: 42}}
	publisher := NewPublisher(transport, hmessaging.EventsStreamName, nil)
	message := hmessaging.Message{
		ID:        "event-1",
		Subject:   "io.platform-orchestrator.project-created",
		Data:      []byte(`{"id":"project-1"}`),
		Header:    hmessaging.Header{"content-type": {"application/json"}},
		CreatedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	if err := publisher.Publish(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if transport.message.Subject != message.Subject || string(transport.message.Data) != string(message.Data) {
		t.Fatalf("published NATS message = %#v", transport.message)
	}
	if got := transport.message.Header.Get("content-type"); got != "application/json" {
		t.Fatalf("content-type header = %q", got)
	}
	if got := transport.message.Header.Get(hmessaging.HeaderCreatedAt); got != message.CreatedAt.Format(time.RFC3339Nano) {
		t.Fatalf("created-at header = %q", got)
	}
	if got := transport.message.Header.Get(hmessaging.HeaderExpiresAt); got != message.ExpiresAt.Format(time.RFC3339Nano) {
		t.Fatalf("expires-at header = %q", got)
	}
	if len(transport.options) != 3 {
		t.Fatalf("publish option count = %d, want message ID, expected stream, and TTL", len(transport.options))
	}
}

func TestPublisherRejectsWrongOrMissingAcknowledgement(t *testing.T) {
	message := hmessaging.Message{ID: "event-1", Subject: "subject", Data: []byte("body")}
	for _, test := range []struct {
		name string
		ack  *jetstream.PubAck
	}{
		{name: "nil", ack: nil},
		{name: "empty", ack: &jetstream.PubAck{}},
		{name: "wrong stream", ack: &jetstream.PubAck{Stream: "OTHER"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			publisher := NewPublisher(&recordingJetStreamPublisher{ack: test.ack}, hmessaging.EventsStreamName, nil)
			if err := publisher.Publish(context.Background(), message); err == nil {
				t.Fatal("Publish() accepted an invalid acknowledgement")
			}
		})
	}
}

func TestPublisherRejectsExpiredMessageBeforeTransport(t *testing.T) {
	transport := &recordingJetStreamPublisher{ack: &jetstream.PubAck{Stream: hmessaging.EventsStreamName}}
	publisher := NewPublisher(transport, hmessaging.EventsStreamName, nil)
	publisher.now = func() time.Time { return time.Unix(100, 0) }
	err := publisher.Publish(context.Background(), hmessaging.Message{
		ID: "expired", Subject: "subject", Data: []byte("body"), ExpiresAt: time.Unix(99, 0),
	})
	if !errors.Is(err, ErrMessageExpired) {
		t.Fatalf("Publish() error = %v, want ErrMessageExpired", err)
	}
	if transport.message != nil {
		t.Fatal("expired message reached the transport")
	}
}
