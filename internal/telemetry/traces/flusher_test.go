package traces

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/runner"
	"github.com/neonmei/szgen/internal/runner/executors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// slowExporter counts exported spans, taking long enough for a full queue to drop spans.
type slowExporter struct {
	exported atomic.Int64
}

func (e *slowExporter) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	time.Sleep(10 * time.Millisecond)
	e.exported.Add(int64(len(spans)))
	return nil
}

func (e *slowExporter) Shutdown(context.Context) error { return nil }

// flushRecorder records ended spans and calls onFlush on every flush.
type flushRecorder struct {
	*tracetest.SpanRecorder
	flushes int
	onFlush func(context.Context) error
}

func (r *flushRecorder) ForceFlush(ctx context.Context) error {
	r.flushes++
	return r.onFlush(ctx)
}

// useProcessor installs a global tracer provider with the processor, and a new flusher.
func useProcessor(t *testing.T, processor sdktrace.SpanProcessor) *sdktrace.TracerProvider {
	t.Helper()

	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(processor))
	previousProvider, previousFlusher := otel.GetTracerProvider(), flusher
	otel.SetTracerProvider(tp)
	flusher = &spanFlusher{}
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		flusher = previousFlusher
		_ = tp.Shutdown(context.Background())
	})

	return tp
}

// captureLogs redirects the default logger to a buffer.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &logs
}

// treeTask creates a task that emits a root span with the given number of children.
func treeTask(t *testing.T, children int) *SpanTask {
	t.Helper()

	spans := make([]config.SpanTask, children)
	for i := range spans {
		spans[i] = *config.NewSpanTask()
	}
	task, err := NewSpanTask(*config.NewSpanTask(config.WithChildren(spans...)))
	require.NoError(t, err)

	return task
}

func TestSpanTaskDoesNotDropSpans(t *testing.T) {
	repeated, err := NewSpanTask(*config.NewSpanTask(config.WithSpanCount(10000), config.WithSpanRate(time.Nanosecond)))
	require.NoError(t, err)

	// Each task is below the flush interval on its own, but together they overflow the queue.
	concurrent := make([]runner.Task, 20)
	for i := range concurrent {
		concurrent[i] = treeTask(t, 399)
	}

	tests := []struct {
		name     string
		tasks    []runner.Task
		expected int64
	}{
		{name: "large tree", tasks: []runner.Task{treeTask(t, 9999)}, expected: 10000},
		{name: "fast repetition", tasks: []runner.Task{repeated}, expected: 10000},
		{name: "concurrent tasks", tasks: concurrent, expected: 8000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exporter := &slowExporter{}
			tp := useProcessor(t, sdktrace.NewBatchSpanProcessor(exporter))

			require.NoError(t, executors.NewConcurrent(nil).Execute(context.Background(), tt.tasks))
			require.NoError(t, tp.ForceFlush(context.Background()))
			assert.Equal(t, tt.expected, exporter.exported.Load())
		})
	}
}

func TestSpanFlusher(t *testing.T) {
	t.Run("small runs are not flushed", func(t *testing.T) {
		recorder := &flushRecorder{SpanRecorder: tracetest.NewSpanRecorder()}
		useProcessor(t, recorder)

		require.NoError(t, treeTask(t, flushInterval-1).Execute(context.Background()))
		assert.Len(t, recorder.Ended(), flushInterval)
		assert.Zero(t, recorder.flushes)
	})

	t.Run("failed flush warns once and is retried later", func(t *testing.T) {
		logs := captureLogs(t)
		recorder := &flushRecorder{
			SpanRecorder: tracetest.NewSpanRecorder(),
			onFlush:      func(context.Context) error { return errors.New("collector unreachable") },
		}
		useProcessor(t, recorder)
		task := treeTask(t, 4*flushInterval)

		require.NoError(t, task.Execute(context.Background()))
		assert.Len(t, recorder.Ended(), 4*flushInterval+1, "spans are emitted anyway")
		assert.Equal(t, 1, recorder.flushes)

		flusher.retryAt = time.Now()
		require.NoError(t, task.Execute(context.Background()))
		assert.Equal(t, 2, recorder.flushes)
		assert.Equal(t, 1, strings.Count(logs.String(), "Failed to flush spans"))

		flusher.retryAt = time.Now()
		recorder.onFlush = func(context.Context) error { return nil }
		require.NoError(t, task.Execute(context.Background()))
		assert.Greater(t, recorder.flushes, 3, "periodic flushes resume once one succeeds")
	})

	t.Run("cancellation interrupts the flush and the tree", func(t *testing.T) {
		logs := captureLogs(t)
		ctx, cancel := context.WithCancel(context.Background())
		recorder := &flushRecorder{
			SpanRecorder: tracetest.NewSpanRecorder(),
			onFlush: func(ctx context.Context) error {
				cancel()
				<-ctx.Done()
				return ctx.Err()
			},
		}
		useProcessor(t, recorder)

		assert.ErrorIs(t, treeTask(t, 4*flushInterval).Execute(ctx), context.Canceled)
		assert.Len(t, recorder.Ended(), flushInterval+1)
		assert.NotContains(t, logs.String(), "Failed to flush spans")
	})
}
