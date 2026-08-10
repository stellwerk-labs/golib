package hstandardoutbox

import (
	"context"
	"fmt"
	"time"

	"github.com/lib/pq"
	"go.uber.org/zap"
)

func InsertPendingEventMessages(ctx context.Context, sqlContext SQLContext, messages []*PendingEventMessage) ([]*PendingEventMessage, error) {
	if len(messages) == 0 {
		return nil, nil
	}
	subjects := make([]string, 0, len(messages))
	exchanges := make([]string, 0, len(messages))
	payloads := make([]string, 0, len(messages))
	expirations := make([]int32, 0, len(messages))
	for index, message := range messages {
		switch {
		case message == nil:
			return nil, fmt.Errorf("message %d must not be nil", index)
		case message.Id != 0:
			return nil, fmt.Errorf("message %d id must not be set", index)
		case !message.CreatedAt.IsZero():
			return nil, fmt.Errorf("message %d creation time must not be set", index)
		case message.Subject == "":
			return nil, fmt.Errorf("message %d subject must not be empty", index)
		case len(message.Payload) == 0:
			return nil, fmt.Errorf("message %d payload must not be empty", index)
		case message.Expiration < 0:
			return nil, fmt.Errorf("message %d expiration must not be negative", index)
		}
		subjects = append(subjects, message.Subject)
		exchanges = append(exchanges, legacyExchange)
		payloads = append(payloads, string(message.Payload))
		expiration := message.Expiration / time.Second
		if expiration > time.Duration(^uint32(0)>>1) {
			return nil, fmt.Errorf("message %d expiration exceeds database integer range", index)
		}
		expirations = append(expirations, int32(expiration))
	}

	rows, err := sqlContext.QueryContext(ctx, `
INSERT INTO pending_event_messages (created_at, routing_key, exchange, payload, expiration_seconds)
SELECT timezone('UTC', now()), subject, exchange, payload::jsonb, expiration
FROM unnest($1::text[], $2::text[], $3::text[], $4::integer[]) AS values(subject, exchange, payload, expiration)
RETURNING id, created_at
`, pq.StringArray(subjects), pq.StringArray(exchanges), pq.StringArray(payloads), pq.Int32Array(expirations))
	if err != nil {
		return nil, fmt.Errorf("insert pending event messages: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			zap.L().Error("failed to close inserted pending event message rows", zap.Error(closeErr))
		}
	}()

	inserted := make([]*PendingEventMessage, 0, len(messages))
	for index := 0; rows.Next(); index++ {
		message := messages[index]
		if err := rows.Scan(&message.Id, &message.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan inserted pending event message: %w", err)
		}
		message.CreatedAt = message.CreatedAt.UTC()
		inserted = append(inserted, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate inserted pending event messages: %w", err)
	}
	if len(inserted) != len(messages) {
		return nil, fmt.Errorf("insert pending event messages: expected %d returned rows, got %d", len(messages), len(inserted))
	}
	return inserted, nil
}
