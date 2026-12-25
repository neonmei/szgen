package traces

import (
	"context"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestNewTask(t *testing.T) {
	t.Run("invalid config", func(t *testing.T) {
		_, err := NewTask(config.SpanTask{})
		assert.ErrorContains(t, err, "span name cannot be empty")
	})

	t.Run("tree", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewTask(*config.NewSpanTask(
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
		task, err := NewTask(*config.NewSpanTask(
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
		assert.Len(t, perTrace, 3, "each iteration is a fresh trace")
		for _, count := range perTrace {
			assert.Equal(t, 2, count, "each iteration emits the whole tree")
		}
	})

	t.Run("repetition joins a fixed external trace", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewTask(*config.NewSpanTask(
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

	t.Run("cancelled context", func(t *testing.T) {
		recorder := recordSpans(t)
		task, err := NewTask(*config.NewSpanTask(config.WithSpanRate(time.Millisecond)))
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		assert.ErrorIs(t, task.Execute(ctx), context.Canceled)
		assert.Empty(t, recorder.Ended())
	})
}
