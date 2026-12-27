package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/neonmei/szgen/internal/runner"
	"github.com/neonmei/szgen/internal/telemetry/metrics/generators"
	"go.opentelemetry.io/otel/trace"
)

type valueRecorder[T int64 | float64] func(context.Context, T)

type (
	Option      func(*taskOptions)
	taskOptions struct {
		spanContext trace.SpanContext
	}
)

// WithSpanContext sets the span context placed on the measurement context so the
// SDK can record trace-correlated exemplars.
func WithSpanContext(sc trace.SpanContext) Option {
	return func(o *taskOptions) { o.spanContext = sc }
}

type metricTask[T int64 | float64] struct {
	recorder    valueRecorder[T]
	genIter     generators.ValueGenerator[T]
	genInterval time.Duration
	taskName    string
	spanContext trace.SpanContext
}

func (im *metricTask[T]) Name() string {
	return im.taskName
}

func (im *metricTask[T]) Execute(ctx context.Context) error {
	slog.Info("Iterator task running", "metric", im.taskName, "interval", im.genInterval)

	if im.spanContext.IsValid() {
		ctx = trace.ContextWithSpanContext(ctx, im.spanContext)
	}
	spanContext := trace.SpanContextFromContext(ctx)

	ticker := time.NewTicker(im.genInterval)
	defer ticker.Stop()

	for value := range im.genIter {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			im.recorder(ctx, value)
			args := []any{"metric", im.taskName, "value", value}
			if spanContext.IsValid() {
				args = append(args, "trace_id", spanContext.TraceID().String(), "span_id", spanContext.SpanID().String())
			}
			slog.Debug("Recorded data point", args...)
		}
	}

	slog.Info("Completed execution", "metric", im.taskName)
	return nil
}

// NewTask creates a runnable task from model (file, cli, etc) configuration.
// The context here allows cancelling generation at the producer (i.e: value generator) level.
func NewTask(ctx context.Context, mTask config.MetricTask, opts ...Option) (runner.Task, error) {
	if err := mTask.Validate(); err != nil {
		return nil, err
	}

	var o taskOptions
	for _, opt := range opts {
		opt(&o)
	}

	switch mTask.Type {
	case consts.ValueTypeInt64:
		return newInstrument[int64](ctx, mTask, o.spanContext)
	case consts.ValueTypeFloat64:
		return newInstrument[float64](ctx, mTask, o.spanContext)
	default:
		return nil, fmt.Errorf("unsupported metric type: %s", mTask.Type)
	}
}
