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

// SpanTask emits a single synthetic span: it starts now and ends its duration later,
// with synthetic timestamps, so it completes immediately without waiting.
type SpanTask struct {
	cfg config.SpanTask
	sc  trace.SpanContext
}

// NewSpanTask creates a task that emits the configured span.
func NewSpanTask(cfg config.SpanTask) (*SpanTask, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &SpanTask{cfg: cfg}, nil
}

func (t *SpanTask) Name() string {
	return t.cfg.Name
}

// SpanContext returns the context of the emitted span, valid after a successful Execute.
func (t *SpanTask) SpanContext() trace.SpanContext {
	return t.sc
}

func (t *SpanTask) Execute(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	parent, err := remoteParent(t.cfg.TraceID, t.cfg.ParentSpanID)
	if err != nil {
		return err
	}
	if parent.IsValid() {
		ctx = trace.ContextWithRemoteSpanContext(ctx, parent)
	}

	start := time.Now()
	_, span := tracer().Start(ctx, t.cfg.Name,
		trace.WithTimestamp(start),
		trace.WithSpanKind(spanKind(t.cfg.Kind)),
		trace.WithAttributes(telemetry.ParseAttributes(t.cfg.Attributes)...),
	)

	if status := spanStatus(t.cfg.Status); status != codes.Unset {
		span.SetStatus(status, t.cfg.StatusDescription)
	}
	span.End(trace.WithTimestamp(start.Add(t.cfg.Duration)))

	t.sc = span.SpanContext()
	slog.Debug("Emitted span",
		"span", t.cfg.Name,
		"trace_id", t.sc.TraceID().String(),
		"span_id", t.sc.SpanID().String(),
	)
	return nil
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
