package hstandardoutbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stellwerk-labs/golib/hmessaging"
	"github.com/stellwerk-labs/golib/hmessaging/reliableoutbox"
	"go.uber.org/zap"
)

const legacyExchange = "platform-orchestrator-default"

// MessageIDPrefix scopes database sequence IDs across services.
var MessageIDPrefix = ""

type PendingEventMessage struct {
	Id         int64
	CreatedAt  time.Time
	Subject    string
	Payload    json.RawMessage
	Expiration time.Duration
}

func (p *PendingEventMessage) Message() hmessaging.Message {
	expiresAt := time.Time{}
	if p.Expiration > 0 && !p.CreatedAt.IsZero() {
		expiresAt = p.CreatedAt.Add(p.Expiration)
	}
	return hmessaging.Message{
		ID:        MessageIDPrefix + strconv.FormatInt(p.Id, 10),
		Subject:   p.Subject,
		Data:      append([]byte(nil), p.Payload...),
		CreatedAt: p.CreatedAt,
		ExpiresAt: expiresAt,
	}
}

var _ reliableoutbox.PendingMessage = (*PendingEventMessage)(nil)

type SQLContext interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type SQLStore struct{ SQLContext }

func SQLContextAsReliableOutbox(sqlContext SQLContext) *SQLStore {
	return &SQLStore{SQLContext: sqlContext}
}

func (s *SQLStore) Complete(ctx context.Context, messageID string) error {
	rawID := strings.TrimPrefix(messageID, MessageIDPrefix)
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return fmt.Errorf("parse outbox message id %q: %w", messageID, err)
	}
	if _, err := s.ExecContext(ctx, `DELETE FROM pending_event_messages WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete pending event message: %w", err)
	}
	return nil
}

func (s *SQLStore) LoadPage(ctx context.Context) ([]*PendingEventMessage, bool, error) {
	const pageSize = 10
	rows, err := s.QueryContext(ctx, `SELECT id, created_at, routing_key, payload, expiration_seconds FROM pending_event_messages ORDER BY id LIMIT $1`, pageSize+1)
	if err != nil {
		return nil, true, fmt.Errorf("list pending event messages: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			zap.L().Error("failed to close pending event message rows", zap.Error(closeErr))
		}
	}()

	messages := make([]*PendingEventMessage, 0, pageSize)
	more := false
	for rows.Next() {
		if len(messages) == pageSize {
			more = true
			break
		}
		message := new(PendingEventMessage)
		var expirationSeconds int64
		if err := rows.Scan(&message.Id, &message.CreatedAt, &message.Subject, &message.Payload, &expirationSeconds); err != nil {
			return messages, true, fmt.Errorf("scan pending event message: %w", err)
		}
		message.CreatedAt = message.CreatedAt.UTC()
		message.Expiration = time.Duration(expirationSeconds) * time.Second
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return messages, true, fmt.Errorf("iterate pending event messages: %w", err)
	}
	return messages, more, nil
}
