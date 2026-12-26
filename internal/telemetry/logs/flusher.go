package logs

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/neonmei/szgen/internal/consts"
	otel_log "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
)

// flushInterval is the number of log records emitted between flushes, one less than the
// default batch size (512) of the SDK's batch log processor so the export happens in the
// flush, which returns its error, and not in the background.
const flushInterval = 511

// flusher is shared by all tasks because they all emit into the queue of the global logger provider.
var flusher = &logFlusher{}

// logFlusher emits records and flushes them periodically so fast synthetic runs do not
// overflow the batch processor's queue (2048 by default) and drop records silently.
type logFlusher struct {
	mu      sync.Mutex
	pending int
	retryAt time.Time
}

// emit emits the record after making room for it. Other tasks wait during a flush instead of
// filling the queue.
func (f *logFlusher) emit(ctx context.Context, logger otel_log.Logger, rec otel_log.Record) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.pending >= flushInterval {
		f.flush(ctx)
	}

	logger.Emit(ctx, rec)
	f.pending++
}

func (f *logFlusher) flush(ctx context.Context) {
	provider, ok := global.GetLoggerProvider().(interface{ ForceFlush(context.Context) error })
	if !ok || time.Now().Before(f.retryAt) {
		return
	}

	flushCtx, cancel := context.WithTimeout(ctx, consts.DefaultFlushTimeout)
	defer cancel()

	err := provider.ForceFlush(flushCtx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		if f.retryAt.IsZero() {
			slog.Warn("Failed to flush logs, some will be lost", "error", err)
		}
		f.retryAt = time.Now().Add(consts.DefaultFlushRetryDelay)
		return
	}

	f.pending = 0
	f.retryAt = time.Time{}
}
