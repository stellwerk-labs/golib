package reliableoutbox

import (
	"context"
	"errors"
	"testing"

	"github.com/stellwerk-labs/golib/hmessaging"
)

type pendingMessage struct{ message hmessaging.Message }

func (p pendingMessage) Message() hmessaging.Message { return p.message }

func TestFlushNextPagePublishesThenCompletes(t *testing.T) {
	storage := new(InMemoryStorage[pendingMessage])
	storage.Put([]pendingMessage{{message: hmessaging.Message{ID: "1", Subject: "subject", Data: []byte("body")}}})
	publisher := new(hmessaging.RecordingPublisher)

	more, err := FlushNextPage(context.Background(), nil, storage, 1, publisher)
	if err != nil {
		t.Fatal(err)
	}
	if more {
		t.Fatal("FlushNextPage() reported another page")
	}
	if messages := publisher.Messages(); len(messages) != 1 || messages[0].ID != "1" {
		t.Fatalf("published messages = %#v", messages)
	}
	remaining, _, err := storage.LoadPage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("completed message remained in store: %#v", remaining)
	}
}

func TestFlushNextPageRetainsMessageWhenPublishFails(t *testing.T) {
	storage := new(InMemoryStorage[pendingMessage])
	storage.Put([]pendingMessage{{message: hmessaging.Message{ID: "1", Subject: "subject", Data: []byte("body")}}})
	publisher := new(hmessaging.RecordingPublisher)
	publisher.AddError(errors.New("broker unavailable"))

	if _, err := FlushNextPage(context.Background(), nil, storage, 1, publisher); err == nil {
		t.Fatal("FlushNextPage() succeeded despite publish failure")
	}
	remaining, _, err := storage.LoadPage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 {
		t.Fatalf("message was lost after publish failure: %#v", remaining)
	}
}
