package hnats

import (
	"slices"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stellwerk-labs/golib/hmessaging"
)

func TestStandardStreamTopology(t *testing.T) {
	events := EventsStreamConfig(3)
	if events.Name != hmessaging.EventsStreamName || events.Retention != jetstream.LimitsPolicy || events.Replicas != 3 || events.MaxBytes != eventsStreamMaxBytes || !events.AllowMsgTTL || !slices.Equal(events.Subjects, []string{hmessaging.EventsSubjectPattern}) {
		t.Fatalf("events stream config = %#v", events)
	}
	commands := RunnerCommandsStreamConfig(0)
	if commands.Name != hmessaging.RunnerCommandsStreamName || commands.Retention != jetstream.WorkQueuePolicy || commands.Replicas != 1 || commands.MaxAge != 30*24*time.Hour || commands.MaxBytes != runnerCommandsMaxBytes || !commands.AllowMsgTTL || !slices.Equal(commands.Subjects, []string{RunnerCommandsSubjectPattern}) {
		t.Fatalf("runner commands stream config = %#v", commands)
	}
	deadLetters := DeadLettersStreamConfig(2)
	if deadLetters.Retention != jetstream.LimitsPolicy || deadLetters.MaxAge != 90*24*time.Hour || deadLetters.MaxBytes != deadLettersStreamMaxBytes || !slices.Equal(deadLetters.Subjects, []string{hmessaging.DeadLetterSubjectPrefix + ".>"}) {
		t.Fatalf("dead-letter stream config = %#v", deadLetters)
	}
	runnerEvents := RunnerEventsStreamConfig(2)
	if runnerEvents.Retention != jetstream.LimitsPolicy || runnerEvents.MaxBytes != runnerEventsStreamMaxBytes || !slices.Equal(runnerEvents.Subjects, []string{RunnerEventsSubjectPattern}) {
		t.Fatalf("runner events stream config = %#v", runnerEvents)
	}
}
