package hnats

import (
	"context"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/stellwerk-labs/golib/hmessaging"
)

const (
	RunnerCommandsSubjectPattern = "po.v1.orgs.*.runners.*.commands"
	RunnerEventsSubjectPattern   = "po.v1.orgs.*.runners.*.events.>"

	eventsStreamMaxBytes       int64 = 1 << 30
	runnerCommandsMaxBytes     int64 = 512 << 20
	runnerEventsStreamMaxBytes int64 = 1 << 30
	deadLettersStreamMaxBytes  int64 = 512 << 20
)

func NewJetStream(connection *nats.Conn) (jetstream.JetStream, error) {
	js, err := jetstream.New(connection)
	if err != nil {
		return nil, fmt.Errorf("create JetStream context: %w", err)
	}
	return js, nil
}

func EnsureStream(ctx context.Context, js jetstream.JetStream, config jetstream.StreamConfig) (jetstream.Stream, error) {
	stream, err := js.CreateOrUpdateStream(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("ensure JetStream stream %q: %w", config.Name, err)
	}
	return stream, nil
}

func EventsStreamConfig(replicas int) jetstream.StreamConfig {
	return standardLimitsStream(hmessaging.EventsStreamName, []string{hmessaging.EventsSubjectPattern}, replicas, 30*24*time.Hour, eventsStreamMaxBytes)
}

func RunnerEventsStreamConfig(replicas int) jetstream.StreamConfig {
	return standardLimitsStream(hmessaging.RunnerEventsStreamName, []string{RunnerEventsSubjectPattern}, replicas, 30*24*time.Hour, runnerEventsStreamMaxBytes)
}

func DeadLettersStreamConfig(replicas int) jetstream.StreamConfig {
	return standardLimitsStream(hmessaging.DeadLettersStreamName, []string{hmessaging.DeadLetterSubjectPrefix + ".>"}, replicas, 90*24*time.Hour, deadLettersStreamMaxBytes)
}

func RunnerCommandsStreamConfig(replicas int) jetstream.StreamConfig {
	if replicas < 1 {
		replicas = 1
	}
	return jetstream.StreamConfig{
		Name:         hmessaging.RunnerCommandsStreamName,
		Description:  "Durable commands addressed to orchestrator runners",
		Subjects:     []string{RunnerCommandsSubjectPattern},
		Retention:    jetstream.WorkQueuePolicy,
		Storage:      jetstream.FileStorage,
		Replicas:     replicas,
		MaxAge:       30 * 24 * time.Hour,
		Discard:      jetstream.DiscardOld,
		Duplicates:   10 * time.Minute,
		AllowMsgTTL:  true,
		AllowDirect:  true,
		MaxConsumers: -1,
		MaxMsgs:      -1,
		MaxBytes:     runnerCommandsMaxBytes,
	}
}

func standardLimitsStream(name string, subjects []string, replicas int, maxAge time.Duration, maxBytes int64) jetstream.StreamConfig {
	if replicas < 1 {
		replicas = 1
	}
	return jetstream.StreamConfig{
		Name:         name,
		Subjects:     subjects,
		Retention:    jetstream.LimitsPolicy,
		Storage:      jetstream.FileStorage,
		Replicas:     replicas,
		MaxAge:       maxAge,
		Discard:      jetstream.DiscardOld,
		Duplicates:   10 * time.Minute,
		AllowMsgTTL:  true,
		AllowDirect:  true,
		MaxConsumers: -1,
		MaxMsgs:      -1,
		MaxBytes:     maxBytes,
	}
}

func EnsureStandardStreams(ctx context.Context, js jetstream.JetStream, replicas int) error {
	configs := []jetstream.StreamConfig{
		EventsStreamConfig(replicas),
		RunnerCommandsStreamConfig(replicas),
		RunnerEventsStreamConfig(replicas),
		DeadLettersStreamConfig(replicas),
	}
	for _, config := range configs {
		if _, err := EnsureStream(ctx, js, config); err != nil {
			return err
		}
	}
	return nil
}

type DurableConsumerConfig struct {
	Stream         string
	Durable        string
	FilterSubjects []string
	MaxDeliver     int
	AckWait        time.Duration
	MaxAckPending  int
	TimeoutBackOff []time.Duration
}

func EnsureDurableConsumer(ctx context.Context, js jetstream.JetStream, config DurableConsumerConfig) (jetstream.Consumer, error) {
	if config.Stream == "" || config.Durable == "" {
		return nil, fmt.Errorf("stream and durable consumer names must not be empty")
	}
	if config.MaxDeliver < 1 {
		config.MaxDeliver = 10
	}
	if config.AckWait <= 0 {
		config.AckWait = time.Minute
	}
	if config.MaxAckPending == 0 {
		config.MaxAckPending = 100
	}
	consumerConfig := jetstream.ConsumerConfig{
		Name:           config.Durable,
		Durable:        config.Durable,
		AckPolicy:      jetstream.AckExplicitPolicy,
		AckWait:        config.AckWait,
		MaxDeliver:     config.MaxDeliver,
		MaxAckPending:  config.MaxAckPending,
		ReplayPolicy:   jetstream.ReplayInstantPolicy,
		DeliverPolicy:  jetstream.DeliverAllPolicy,
		FilterSubjects: config.FilterSubjects,
		BackOff:        config.TimeoutBackOff,
	}
	if len(config.FilterSubjects) == 1 {
		consumerConfig.FilterSubject = config.FilterSubjects[0]
		consumerConfig.FilterSubjects = nil
	}
	consumer, err := js.CreateOrUpdateConsumer(ctx, config.Stream, consumerConfig)
	if err != nil {
		return nil, fmt.Errorf("ensure durable consumer %q on stream %q: %w", config.Durable, config.Stream, err)
	}
	return consumer, nil
}
