package hmessaging

import (
	"context"
	"errors"

	"github.com/stellwerk-labs/golib/htelemetry"
	"go.uber.org/zap"
)

// HeaderCarrier adapts message headers to the common telemetry carrier.
type HeaderCarrier Header

func (c HeaderCarrier) Set(key, value string) {
	c[key] = []string{value}
}

func (c HeaderCarrier) ForeachKey(handler func(key, value string) error) error {
	for key, values := range c {
		for _, value := range values {
			if err := handler(key, value); err != nil {
				return err
			}
		}
	}
	return nil
}

func InjectTrace(ctx context.Context, logger *zap.Logger, header Header) Header {
	if header == nil {
		header = Header{}
	} else {
		header = header.Clone()
	}
	if span, found := htelemetry.SpanFromContext(ctx); found {
		if err := htelemetry.Inject(span.Context(), HeaderCarrier(header)); err != nil && logger != nil {
			logger.Warn("failed to inject trace into message", zap.Error(err))
		}
	}
	return header
}

func ExtractSpanOptions(logger *zap.Logger, header Header) []htelemetry.StartSpanOption {
	if len(header) == 0 {
		return nil
	}
	spanContext, err := htelemetry.Extract(HeaderCarrier(header))
	if err != nil {
		if logger != nil && !errors.Is(err, htelemetry.ErrSpanContextNotFound) {
			logger.Warn("failed to extract trace from message", zap.Error(err))
		}
		return nil
	}
	return []htelemetry.StartSpanOption{htelemetry.ChildOf(spanContext)}
}
