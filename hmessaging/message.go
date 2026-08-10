package hmessaging

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	HeaderMessageID = "Nats-Msg-Id"
	HeaderCreatedAt = "Po-Created-At"
	HeaderExpiresAt = "Po-Expires-At"
)

// Header contains transport-independent message metadata.
type Header map[string][]string

func (h Header) Clone() Header {
	if h == nil {
		return nil
	}
	out := make(Header, len(h))
	for key, values := range h {
		out[key] = slices.Clone(values)
	}
	return out
}

func (h Header) Get(key string) string {
	for existingKey, values := range h {
		if strings.EqualFold(existingKey, key) && len(values) > 0 {
			return values[0]
		}
	}
	return ""
}

func (h Header) Set(key, value string) {
	for existingKey := range h {
		if strings.EqualFold(existingKey, key) {
			delete(h, existingKey)
		}
	}
	h[key] = []string{value}
}

// Message is the durable unit exchanged between orchestrator components.
type Message struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	Data      []byte    `json:"data"`
	Header    Header    `json:"headers,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

func (m Message) Clone() Message {
	m.Data = slices.Clone(m.Data)
	m.Header = m.Header.Clone()
	return m
}

func (m Message) Validate() error {
	if strings.TrimSpace(m.ID) == "" {
		return errors.New("message id must not be empty")
	}
	if strings.TrimSpace(m.Subject) == "" {
		return errors.New("message subject must not be empty")
	}
	if len(m.Data) == 0 {
		return errors.New("message data must not be empty")
	}
	if !m.ExpiresAt.IsZero() && !m.CreatedAt.IsZero() && m.ExpiresAt.Before(m.CreatedAt) {
		return errors.New("message expiration must not precede creation")
	}
	return nil
}

type Publisher interface {
	Publish(ctx context.Context, message Message) error
}

type PublisherFunc func(context.Context, Message) error

func (f PublisherFunc) Publish(ctx context.Context, message Message) error {
	return f(ctx, message)
}

// RecordingPublisher is a deterministic publisher for unit tests.
type RecordingPublisher struct {
	mu       sync.Mutex
	messages []Message
	errors   []error
}

func (p *RecordingPublisher) Publish(ctx context.Context, message Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := message.Validate(); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.errors) > 0 {
		err := p.errors[0]
		p.errors = p.errors[1:]
		return err
	}
	p.messages = append(p.messages, message.Clone())
	return nil
}

func (p *RecordingPublisher) AddError(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.errors = append(p.errors, err)
}

func (p *RecordingPublisher) Messages() []Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Message, len(p.messages))
	for i := range p.messages {
		out[i] = p.messages[i].Clone()
	}
	return out
}

// MergeHeaders returns a deep copy containing values from both inputs.
func MergeHeaders(base, extra Header) Header {
	out := base.Clone()
	if out == nil {
		out = Header{}
	}
	for key, values := range extra {
		out[key] = slices.Clone(values)
	}
	return out
}

// EqualHeaders exists primarily for transport adapter tests.
func EqualHeaders(left, right Header) bool {
	return maps.EqualFunc(left, right, slices.Equal)
}

func ExpirationDuration(message Message, now time.Time) (time.Duration, bool) {
	if message.ExpiresAt.IsZero() {
		return 0, false
	}
	remaining := message.ExpiresAt.Sub(now)
	if remaining <= 0 {
		return 0, true
	}
	return remaining, false
}

func ValidateSubjectToken(name, value string) error {
	if value == "" {
		return fmt.Errorf("%s must not be empty", name)
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return fmt.Errorf("%s contains invalid NATS subject token character %q", name, r)
	}
	return nil
}
