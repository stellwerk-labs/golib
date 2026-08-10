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

type testJetStreamMessage struct {
	metadata    *jetstream.MsgMetadata
	metadataErr error
	header      nats.Header
	subject     string
	data        []byte
	acked       bool
	terminated  bool
	nakDelays   []time.Duration
}

func (m *testJetStreamMessage) Metadata() (*jetstream.MsgMetadata, error) {
	return m.metadata, m.metadataErr
}
func (m *testJetStreamMessage) Data() []byte                    { return m.data }
func (m *testJetStreamMessage) Headers() nats.Header            { return m.header }
func (m *testJetStreamMessage) Subject() string                 { return m.subject }
func (m *testJetStreamMessage) Reply() string                   { return "" }
func (m *testJetStreamMessage) Ack() error                      { m.acked = true; return nil }
func (m *testJetStreamMessage) DoubleAck(context.Context) error { m.acked = true; return nil }
func (m *testJetStreamMessage) Nak() error                      { m.nakDelays = append(m.nakDelays, 0); return nil }
func (m *testJetStreamMessage) NakWithDelay(delay time.Duration) error {
	m.nakDelays = append(m.nakDelays, delay)
	return nil
}
func (m *testJetStreamMessage) InProgress() error           { return nil }
func (m *testJetStreamMessage) Term() error                 { m.terminated = true; return nil }
func (m *testJetStreamMessage) TermWithReason(string) error { m.terminated = true; return nil }

func newTestJetStreamMessage(attempt uint64) *testJetStreamMessage {
	return &testJetStreamMessage{
		metadata: &jetstream.MsgMetadata{
			Sequence:     jetstream.SequencePair{Stream: 7, Consumer: 8},
			NumDelivered: attempt,
			Timestamp:    time.Unix(100, 0),
			Stream:       hmessaging.RunnerCommandsStreamName,
		},
		header: nats.Header{
			hmessaging.HeaderMessageID: {"command-1"},
			hmessaging.HeaderCreatedAt: {"2026-08-06T12:00:00.123456789Z"},
			hmessaging.HeaderExpiresAt: {"2026-08-06T13:00:00.123456789Z"},
		},
		subject: "po.v1.orgs.nhl.runners.runner-1.commands",
		data:    []byte(`{"command":"deploy"}`),
	}
}

func TestConsumerAcknowledgesSuccessfulHandler(t *testing.T) {
	raw := newTestJetStreamMessage(1)
	var got hmessaging.Delivery
	consumer := &Consumer{
		handler: func(_ context.Context, delivery hmessaging.Delivery) error { got = delivery; return nil },
		config:  ProcessingConfig{MaxDeliveries: 3, RetryBackOff: []time.Duration{time.Second}},
	}
	consumer.handle(context.Background(), raw)
	if !raw.acked || raw.terminated || len(raw.nakDelays) != 0 {
		t.Fatalf("ack state: ack=%v term=%v naks=%v", raw.acked, raw.terminated, raw.nakDelays)
	}
	if got.ID != "command-1" || got.Attempt != 1 || got.Subject != raw.subject {
		t.Fatalf("delivery = %#v", got)
	}
	if got.CreatedAt.Format(time.RFC3339Nano) != "2026-08-06T12:00:00.123456789Z" || got.ExpiresAt.Format(time.RFC3339Nano) != "2026-08-06T13:00:00.123456789Z" {
		t.Fatalf("delivery timestamps = %s, %s", got.CreatedAt, got.ExpiresAt)
	}
}

func TestConsumerUsesRequestedRetryDelay(t *testing.T) {
	raw := newTestJetStreamMessage(1)
	consumer := &Consumer{
		handler: func(context.Context, hmessaging.Delivery) error {
			return hmessaging.NewRetryErrorWithDelay(errors.New("busy"), 17*time.Second)
		},
		config: ProcessingConfig{MaxDeliveries: 3, RetryBackOff: []time.Duration{time.Second}},
	}
	consumer.handle(context.Background(), raw)
	if len(raw.nakDelays) != 1 || raw.nakDelays[0] != 17*time.Second || raw.acked || raw.terminated {
		t.Fatalf("retry state: ack=%v term=%v naks=%v", raw.acked, raw.terminated, raw.nakDelays)
	}
}

func TestConsumerDeadLettersThenTerminatesExhaustedMessage(t *testing.T) {
	raw := newTestJetStreamMessage(3)
	dlq := new(hmessaging.RecordingPublisher)
	consumer := &Consumer{
		handler: func(context.Context, hmessaging.Delivery) error { return errors.New("still failing") },
		config:  ProcessingConfig{MaxDeliveries: 3, RetryBackOff: []time.Duration{time.Second}, DLQPublisher: dlq},
	}
	consumer.handle(context.Background(), raw)
	if !raw.terminated || raw.acked || len(raw.nakDelays) != 0 {
		t.Fatalf("terminal state: ack=%v term=%v naks=%v", raw.acked, raw.terminated, raw.nakDelays)
	}
	messages := dlq.Messages()
	if len(messages) != 1 {
		t.Fatalf("DLQ message count = %d", len(messages))
	}
	if messages[0].Subject != "po.dlq."+raw.subject || messages[0].Header.Get(headerAttempts) != "3" || messages[0].Header.Get(headerOriginalSubject) != raw.subject {
		t.Fatalf("DLQ message = %#v", messages[0])
	}
}

func TestConsumerRetainsTerminalMessageWhenDLQFails(t *testing.T) {
	raw := newTestJetStreamMessage(1)
	dlq := new(hmessaging.RecordingPublisher)
	dlq.AddError(errors.New("DLQ unavailable"))
	consumer := &Consumer{
		handler: func(context.Context, hmessaging.Delivery) error {
			return hmessaging.NewTerminalError(errors.New("invalid"))
		},
		config: ProcessingConfig{MaxDeliveries: 3, RetryBackOff: []time.Duration{11 * time.Second}, DLQPublisher: dlq},
	}
	consumer.handle(context.Background(), raw)
	if raw.terminated || raw.acked || len(raw.nakDelays) != 1 || raw.nakDelays[0] != 11*time.Second {
		t.Fatalf("failure state: ack=%v term=%v naks=%v", raw.acked, raw.terminated, raw.nakDelays)
	}
}

func TestConsumerRetriesMetadataFailure(t *testing.T) {
	raw := newTestJetStreamMessage(1)
	raw.metadataErr = errors.New("metadata unavailable")
	consumer := &Consumer{config: ProcessingConfig{RetryBackOff: []time.Duration{5 * time.Second}}}
	consumer.handle(context.Background(), raw)
	if len(raw.nakDelays) != 1 || raw.nakDelays[0] != 5*time.Second {
		t.Fatalf("metadata failure NAK delays = %v", raw.nakDelays)
	}
}

func TestConsumerRecoversHandlerPanicAndRetries(t *testing.T) {
	raw := newTestJetStreamMessage(1)
	consumer := &Consumer{
		handler: func(context.Context, hmessaging.Delivery) error { panic("broken handler") },
		config:  ProcessingConfig{MaxDeliveries: 3, RetryBackOff: []time.Duration{13 * time.Second}},
	}
	consumer.handle(context.Background(), raw)
	if raw.acked || raw.terminated || len(raw.nakDelays) != 1 || raw.nakDelays[0] != 13*time.Second {
		t.Fatalf("panic state: ack=%v term=%v naks=%v", raw.acked, raw.terminated, raw.nakDelays)
	}
}
