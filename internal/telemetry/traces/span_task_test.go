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

	t.Run("tree", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("checkout"),
			config.WithSpanDuration(30*time.Second),
			config.WithSpanKind(consts.SpanKindServer),
			config.WithSpanRate(time.Millisecond),
			config.WithChildren(
				*config.NewSpanTask(
					config.WithSpanName("db.query"),
					config.WithSpanKind(consts.SpanKindClient),
					config.WithSpanDuration(2*time.Second),
					config.WithSpanStartOffset(time.Second),
					config.WithChildren(*config.NewSpanTask(
						config.WithSpanName("db.connect"),
						config.WithSpanDuration(500*time.Millisecond),
					)),
				),
				*config.NewSpanTask(
					config.WithSpanName("charge.card"),
					config.WithSpanDuration(5*time.Second),
					config.WithSpanStartOffset(6*time.Second),
					config.WithSpanStatus(consts.SpanStatusError),
					config.WithSpanStatusDescription("payment declined"),
				),
			),
		))
		require.NoError(t, err)
		assert.Equal(t, "checkout", task.Name())
		require.NoError(t, task.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 4)
		byName := make(map[string]sdktrace.ReadOnlySpan)
		for _, span := range spans {
			byName[span.Name()] = span
		}
		root, query, connect, charge := byName["checkout"], byName["db.query"], byName["db.connect"], byName["charge.card"]

		for _, span := range spans {
			assert.Equal(t, root.SpanContext().TraceID(), span.SpanContext().TraceID(), "one trace per iteration")
		}
		assert.False(t, root.Parent().IsValid())
		assert.Equal(t, root.SpanContext().SpanID(), query.Parent().SpanID())
		assert.Equal(t, root.SpanContext().SpanID(), charge.Parent().SpanID())
		assert.Equal(t, query.SpanContext().SpanID(), connect.Parent().SpanID())

		assert.Equal(t, 30*time.Second, root.EndTime().Sub(root.StartTime()))
		assert.Equal(t, root.StartTime().Add(time.Second), query.StartTime(), "start offset is relative to the parent")
		assert.Equal(t, query.StartTime(), connect.StartTime(), "no offset: child starts with its parent")
		assert.Equal(t, root.StartTime().Add(6*time.Second), charge.StartTime())
		assert.Equal(t, 2*time.Second, query.EndTime().Sub(query.StartTime()))
		assert.Equal(t, 500*time.Millisecond, connect.EndTime().Sub(connect.StartTime()))

		assert.Equal(t, trace.SpanKindServer, root.SpanKind())
		assert.Equal(t, trace.SpanKindClient, query.SpanKind())
		assert.Equal(t, sdktrace.Status{Code: codes.Error, Description: "payment declined"}, charge.Status())
	})

	t.Run("repetition emits fresh traces", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("job"),
			config.WithSpanCount(3),
			config.WithSpanRate(time.Millisecond),
			config.WithChildren(*config.NewSpanTask(config.WithSpanName("step"))),
		))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 6)
		perTrace := make(map[trace.TraceID]int)
		for _, span := range spans {
			perTrace[span.SpanContext().TraceID()]++
		}
		assert.Len(t, perTrace, 3, "each repetition is a fresh trace")
		for _, count := range perTrace {
			assert.Equal(t, 2, count, "each repetition emits the whole tree")
		}
	})

	t.Run("repetition joins a fixed external trace", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("job"),
			config.WithSpanCount(2),
			config.WithSpanRate(time.Millisecond),
			config.WithTraceID("4bf92f3577b34da6a3ce929d0e0e4736"),
			config.WithParentSpanID("00f067aa0ba902b7"),
		))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 2)
		for _, span := range spans {
			assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", span.SpanContext().TraceID().String())
			assert.Equal(t, "00f067aa0ba902b7", span.Parent().SpanID().String())
		}
		assert.NotEqual(t, spans[0].SpanContext().SpanID(), spans[1].SpanContext().SpanID())
	})

	t.Run("span context is the last repetition", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("job"),
			config.WithSpanCount(3),
			config.WithSpanRate(time.Millisecond),
		))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		spans := recorder.Ended()
		require.Len(t, spans, 3)
		assert.Equal(t, spans[2].SpanContext(), task.SpanContext())
	})

	t.Run("producer and consumer kinds with ok status", func(t *testing.T) {
		recorder := recordSpans(t)
		for _, kind := range []string{consts.SpanKindProducer, consts.SpanKindConsumer} {
			task, err := NewSpanTask(*config.NewSpanTask(
				config.WithSpanName(kind),
				config.WithSpanKind(kind),
				config.WithSpanStatus(consts.SpanStatusOk),
			))
			require.NoError(t, err)
			require.NoError(t, task.Execute(context.Background()))
		}

		spans := recorder.Ended()
		require.Len(t, spans, 2)
		assert.Equal(t, trace.SpanKindProducer, spans[0].SpanKind())
		assert.Equal(t, trace.SpanKindConsumer, spans[1].SpanKind())
		assert.Equal(t, codes.Ok, spans[0].Status().Code)
		assert.Equal(t, codes.Ok, spans[1].Status().Code)
	})

	t.Run("invalid parent ids fail at execute", func(t *testing.T) {
		recordSpans(t)
		// Bypass NewSpanTask validation to exercise the defensive error path in Execute.
		task := &SpanTask{cfg: config.SpanTask{Name: "x", TraceID: "not-hex"}}
		assert.ErrorContains(t, task.Execute(context.Background()), "invalid trace id")
	})

	t.Run("cancellation stops repetition", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewSpanTask(*config.NewSpanTask(
			config.WithSpanName("job"),
			config.WithSpanCount(10),
			config.WithSpanRate(20*time.Millisecond),
		))
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)

		assert.ErrorIs(t, task.Execute(ctx), context.Canceled)
		assert.Less(t, len(recorder.Ended()), 10)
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
