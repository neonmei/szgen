package traces

import (
	"context"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// recordSpans installs a span recorder as the global tracer provider, as the SDK does at runtime.
func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = tp.Shutdown(context.Background())
	})

	return recorder
}

func TestSpanTask(t *testing.T) {
	t.Run("root span", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("checkout"),
			config.WithSpanDuration(30*time.Second),
			config.WithSpanKind(consts.SpanKindServer),
			config.WithSpanAttributes(map[string]any{"http.method": "POST"}),
		))
		require.NoError(t, err)
		assert.Equal(t, "checkout", task.Name())
		require.NoError(t, task.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 1)
		span := spans[0]
		assert.Equal(t, "checkout", span.Name())
		assert.Equal(t, trace.SpanKindServer, span.SpanKind())
		assert.False(t, span.Parent().IsValid())
		assert.Equal(t, 30*time.Second, span.EndTime().Sub(span.StartTime()))
		assert.Equal(t, codes.Unset, span.Status().Code)
		assert.Contains(t, span.Attributes(), attribute.String("http.method", "POST"))
		assert.True(t, task.SpanContext().IsValid())
		assert.Equal(t, span.SpanContext(), task.SpanContext())
	})

	t.Run("status", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanStatus(consts.SpanStatusError),
			config.WithSpanStatusDescription("payment declined"),
		))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 1)
		assert.Equal(t, sdktrace.Status{Code: codes.Error, Description: "payment declined"}, spans[0].Status())
	})

	t.Run("chained spans share a trace", func(t *testing.T) {
		recorder := recordSpans(t)
		parent, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("parent"),
			config.WithSpanDuration(time.Minute),
		))
		require.NoError(t, err)
		require.NoError(t, parent.Execute(context.Background()))

		sc := parent.SpanContext()
		child, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("child"),
			config.WithSpanDuration(time.Second),
			config.WithTraceID(sc.TraceID().String()),
			config.WithParentSpanID(sc.SpanID().String()),
		))
		require.NoError(t, err)
		require.NoError(t, child.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 2)
		assert.Equal(t, sc.TraceID(), child.SpanContext().TraceID())
		assert.Equal(t, sc.SpanID(), spans[1].Parent().SpanID())
		assert.True(t, spans[1].Parent().IsRemote())
		assert.True(t, spans[1].Parent().IsSampled())
	})

	t.Run("trace id without parent synthesizes a parent reference", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithTraceID("4bf92f3577b34da6a3ce929d0e0e4736"),
		))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 1)
		span := spans[0]
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", span.SpanContext().TraceID().String())
		assert.True(t, span.Parent().IsValid())
		assert.True(t, span.Parent().IsRemote())
		assert.NotEqual(t, span.SpanContext().SpanID(), span.Parent().SpanID())
	})

	t.Run("cancelled context", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask())
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		assert.ErrorIs(t, task.Execute(ctx), context.Canceled)
		assert.Empty(t, recorder.Ended())
		assert.False(t, task.SpanContext().IsValid())
	})

	t.Run("invalid config", func(t *testing.T) {
		_, err := NewSpanTask(config.SpanTask{})
		assert.ErrorContains(t, err, "span name cannot be empty")
	})
}
