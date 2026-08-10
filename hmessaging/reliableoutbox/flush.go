package reliableoutbox

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"go.uber.org/zap"

	"github.com/stellwerk-labs/golib/hmessaging"
)

func DefaultScheduledFlushPeriodFunc() time.Duration {
	return time.Minute + time.Duration(rand.Int64N(int64(30*time.Second)))
}

func ScheduledFlushPendingMessages[M PendingMessage](ctx context.Context, store Store[M], publisher hmessaging.Publisher, periodFunc func() time.Duration) {
	if periodFunc == nil {
		periodFunc = DefaultScheduledFlushPeriodFunc
	}
	const parallelism = 2
	more := false
	for {
		if !more {
			timer := time.NewTimer(periodFunc())
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		var err error
		more, err = FlushNextPage(ctx, zap.L(), store, parallelism, publisher)
		if err != nil {
			more = false
			if !errors.Is(err, context.Canceled) {
				zap.L().Error("failure while emitting pending event messages", zap.Error(err))
			}
		}
	}
}
