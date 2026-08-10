package hmessaging

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestHeaderKeysAreCaseInsensitive(t *testing.T) {
	header := Header{"Nats-Msg-Id": {"first"}}
	if got := header.Get("nats-msg-id"); got != "first" {
		t.Fatalf("Get() = %q, want first", got)
	}
	header.Set("NATS-MSG-ID", "second")
	if got := header.Get("Nats-Msg-Id"); got != "second" {
		t.Fatalf("Get() after Set() = %q, want second", got)
	}
	if len(header) != 1 {
		t.Fatalf("Set() retained case-duplicate keys: %#v", header)
	}
}

func TestMessageCloneDoesNotShareMutableData(t *testing.T) {
	original := Message{Data: []byte("body"), Header: Header{"key": {"value"}}}
	clone := original.Clone()
	clone.Data[0] = 'B'
	clone.Header["key"][0] = "changed"
	if string(original.Data) != "body" || original.Header.Get("key") != "value" {
		t.Fatalf("Clone() mutated the original: %#v", original)
	}
}

func TestMessageValidate(t *testing.T) {
	now := time.Now().UTC()
	tests := []struct {
		name    string
		message Message
		wantErr bool
	}{
		{name: "valid", message: Message{ID: "id", Subject: "subject", Data: []byte("{}")}},
		{name: "missing id", message: Message{Subject: "subject", Data: []byte("{}")}, wantErr: true},
		{name: "missing subject", message: Message{ID: "id", Data: []byte("{}")}, wantErr: true},
		{name: "missing data", message: Message{ID: "id", Subject: "subject"}, wantErr: true},
		{name: "invalid expiration", message: Message{ID: "id", Subject: "subject", Data: []byte("{}"), CreatedAt: now, ExpiresAt: now.Add(-time.Second)}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.message.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestRecordingPublisherValidatesAndCopies(t *testing.T) {
	publisher := new(RecordingPublisher)
	message := Message{ID: "id", Subject: "subject", Data: []byte("body")}
	if err := publisher.Publish(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	message.Data[0] = 'B'
	recorded := publisher.Messages()
	if len(recorded) != 1 || string(recorded[0].Data) != "body" {
		t.Fatalf("Messages() = %#v", recorded)
	}

	wantErr := errors.New("unavailable")
	publisher.AddError(wantErr)
	if err := publisher.Publish(context.Background(), Message{ID: "other", Subject: "subject", Data: []byte("body")}); !errors.Is(err, wantErr) {
		t.Fatalf("Publish() error = %v, want %v", err, wantErr)
	}
}
