package traces

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/neonmei/szgen/internal/consts"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// flushInterval is the number of spans ended between flushes, well below the 2048 spans a batch processor
// queues by default before dropping. It is one less than the default export batch so that the export happens
// in the flush, which returns its error, and not in the background.
const flushInterval = sdktrace.DefaultMaxExportBatchSize - 1

// flusher is shared by all tasks because they all end spans into the queue of the global tracer provider.
var flusher = &spanFlusher{}

// spanFlusher ends spans and flushes them periodically, to slow emission down to the pace of the exporter.
// Batch processors already export on their own, but in the background: synthetic spans are ended faster than
// they are exported, and a full queue drops spans silently. The SDK can block instead (sdktrace.WithBlocking),
// but otelconf does not expose that option.
type spanFlusher struct {
	mu      sync.Mutex
	pending int
	// retryAt is set after a failed flush: an unreachable collector must not stall every interval.
	retryAt time.Time
}

// end ends the span, after making room for it. Other tasks wait during a flush instead of filling the queue.
func (f *spanFlusher) end(ctx context.Context, span trace.Span, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.pending >= flushInterval {
		f.flush(ctx)
	}

	span.End(trace.WithTimestamp(at))
	f.pending++
}

func (f *spanFlusher) flush(ctx context.Context) {
	provider, ok := otel.GetTracerProvider().(interface{ ForceFlush(context.Context) error })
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
			slog.Warn("Failed to flush spans, some will be lost", "error", err)
		}
		f.retryAt = time.Now().Add(consts.DefaultFlushRetryDelay)
		return
	}

	f.pending = 0
	f.retryAt = time.Time{}
}
