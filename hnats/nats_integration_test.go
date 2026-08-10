package hnats

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stellwerk-labs/golib/hmessaging"
)

func TestJetStreamPublishDeduplicateAndConsume(t *testing.T) {
	natsURL := os.Getenv("HNATS_URL")
	if natsURL == "" {
		t.Skip("set HNATS_URL to run the NATS JetStream integration test")
	}
	connection, err := Connect(ConnectionConfig{
		URLs: []string{natsURL}, Name: "hnats-integration-test", Token: os.Getenv("HNATS_TOKEN"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	jetStream, err := NewJetStream(connection)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := EnsureStandardStreams(ctx, jetStream, 1); err != nil {
		t.Fatal(err)
	}

	stream, err := jetStream.Stream(ctx, hmessaging.EventsStreamName)
	if err != nil {
		t.Fatal(err)
	}
	before, err := stream.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	suffix := time.Now().UnixNano()
	subject := fmt.Sprintf("io.platform-orchestrator.integration.created.%d", suffix)
	createdAt := time.Now().UTC()
	message := hmessaging.Message{
		ID: fmt.Sprintf("integration-%d", suffix), Subject: subject, Data: []byte(`{}`),
		CreatedAt: createdAt, ExpiresAt: createdAt.Add(time.Hour),
	}
	publisher := NewPublisher(jetStream, hmessaging.EventsStreamName, nil)
	if err := publisher.Publish(ctx, message); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Publish(ctx, message); err != nil {
		t.Fatal(err)
	}
	after, err := stream.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := after.State.Msgs - before.State.Msgs; got != 1 {
		t.Fatalf("duplicate publish stored %d messages, want 1", got)
	}

	durable := fmt.Sprintf("hnats-integration-%d", suffix)
	rawConsumer, err := EnsureDurableConsumer(ctx, jetStream, DurableConsumerConfig{
		Stream: hmessaging.EventsStreamName, Durable: durable, FilterSubjects: []string{subject}, MaxDeliver: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	received := make(chan hmessaging.Delivery, 1)
	consumer, err := NewConsumer(rawConsumer, func(_ context.Context, delivery hmessaging.Delivery) error {
		received <- delivery
		return nil
	}, ProcessingConfig{MaxDeliveries: 3})
	if err != nil {
		t.Fatal(err)
	}
	consumeCtx, stopConsuming := context.WithCancel(context.Background())
	consumerDone := make(chan error, 1)
	go func() { consumerDone <- consumer.Run(consumeCtx) }()
	select {
	case delivery := <-received:
		if delivery.ID != message.ID || delivery.Subject != message.Subject || string(delivery.Data) != string(message.Data) {
			t.Fatalf("delivery = %#v", delivery)
		}
		if !delivery.CreatedAt.Equal(message.CreatedAt) || !delivery.ExpiresAt.Equal(message.ExpiresAt) {
			t.Fatalf("delivery timestamps = %s, %s", delivery.CreatedAt, delivery.ExpiresAt)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stopConsuming()
	select {
	case err := <-consumerDone:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("consumer did not drain before timeout")
	}
}
