package traces

import (
	"context"
	"log/slog"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/neonmei/szgen/internal/telemetry"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// SpanTask emits a synthetic span tree (a span and any configured children), repeated Count
// times spaced by Rate. Spans start now and end their duration later, with synthetic timestamps,
// so a single emission completes immediately without waiting.
type SpanTask struct {
	cfg config.SpanTask
	sc  trace.SpanContext
}

// NewSpanTask creates a task that emits the configured span tree.
func NewSpanTask(cfg config.SpanTask) (*SpanTask, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &SpanTask{cfg: cfg}, nil
}

func (t *SpanTask) Name() string {
	return t.cfg.Name
}

// SpanContext returns the context of the last emitted span, valid after a successful Execute.
func (t *SpanTask) SpanContext() trace.SpanContext {
	return t.sc
}

func (t *SpanTask) Execute(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	// The external parent is resolved once: every repetition joins the same trace when ids are set.
	parent, err := remoteParent(t.cfg.TraceID, t.cfg.ParentSpanID)
	if err != nil {
		return err
	}
	if parent.IsValid() {
		ctx = trace.ContextWithRemoteSpanContext(ctx, parent)
	}

	if t.cfg.Count > 1 {
		slog.Info("Emitting spans", "span", t.cfg.Name, "count", t.cfg.Count, "interval", t.cfg.Rate)
	}

	// The first emission is immediate, further ones are spaced by the rate.
	t.sc = emitSpan(ctx, t.cfg, time.Now())
	if t.cfg.Count == 1 {
		return ctx.Err()
	}

	ticker := time.NewTicker(t.cfg.Rate)
	defer ticker.Stop()

	for i := 1; i < t.cfg.Count; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			t.sc = emitSpan(ctx, t.cfg, time.Now())
		}
	}

	return ctx.Err()
}

// emitSpan emits a span and its children with synthetic timestamps:
// start = parentStart + start offset, end = start + duration. Children are parented through the
// context returned by Start, so a child may end after its parent without breaking the trace.
// Cancelling ctx skips the children that were not emitted yet.
func emitSpan(ctx context.Context, cfg config.SpanTask, parentStart time.Time) trace.SpanContext {
	start := parentStart.Add(cfg.StartOffset)
	ctx, span := tracer().Start(ctx, cfg.Name,
		trace.WithTimestamp(start),
		trace.WithSpanKind(spanKind(cfg.Kind)),
		trace.WithAttributes(telemetry.ParseAttributes(cfg.Attributes)...),
	)

	if status := spanStatus(cfg.Status); status != codes.Unset {
		span.SetStatus(status, cfg.StatusDescription)
	}
	flusher.end(ctx, span, start.Add(cfg.Duration))

	sc := span.SpanContext()
	slog.Debug("Emitted span",
		"span", cfg.Name,
		"trace_id", sc.TraceID().String(),
		"span_id", sc.SpanID().String(),
	)

	for _, child := range cfg.Children {
		if ctx.Err() != nil {
			break
		}
		emitSpan(ctx, child, start)
	}

	return sc
}

func spanKind(kind string) trace.SpanKind {
	switch kind {
	case consts.SpanKindServer:
		return trace.SpanKindServer
	case consts.SpanKindClient:
		return trace.SpanKindClient
	case consts.SpanKindProducer:
		return trace.SpanKindProducer
	case consts.SpanKindConsumer:
		return trace.SpanKindConsumer
	default:
		return trace.SpanKindInternal
	}
}

func spanStatus(status string) codes.Code {
	switch status {
	case consts.SpanStatusOk:
		return codes.Ok
	case consts.SpanStatusError:
		return codes.Error
	default:
		return codes.Unset
	}
}
