package hstandardoutbox

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPendingEventMessageMapsHistoricalRowToTransportNeutralMessage(t *testing.T) {
	previousPrefix := MessageIDPrefix
	MessageIDPrefix = "service-"
	t.Cleanup(func() { MessageIDPrefix = previousPrefix })

	createdAt := time.Date(2026, time.August, 6, 12, 0, 0, 0, time.UTC)
	pending := &PendingEventMessage{
		Id:         42,
		CreatedAt:  createdAt,
		Subject:    "io.platform-orchestrator.project.created",
		Payload:    json.RawMessage(`{"id":"project-1"}`),
		Expiration: time.Hour,
	}
	message := pending.Message()
	if message.ID != "service-42" || message.Subject != pending.Subject || string(message.Data) != string(pending.Payload) {
		t.Fatalf("Message() = %#v", message)
	}
	if !message.CreatedAt.Equal(createdAt) || !message.ExpiresAt.Equal(createdAt.Add(time.Hour)) {
		t.Fatalf("message timestamps = %s, %s", message.CreatedAt, message.ExpiresAt)
	}
	message.Data[0] = 'X'
	if pending.Payload[0] != '{' {
		t.Fatal("Message() returned payload storage by reference")
	}
}

func TestPendingEventMessageWithoutExpirationHasNoExpiry(t *testing.T) {
	message := (&PendingEventMessage{Id: 1, Subject: "subject", Payload: json.RawMessage(`{}`)}).Message()
	if !message.ExpiresAt.IsZero() {
		t.Fatalf("ExpiresAt = %s", message.ExpiresAt)
	}
}
