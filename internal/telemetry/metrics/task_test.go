package metrics

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/telemetry/metrics/generators"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

func TestMetricTask_Execute(t *testing.T) {
	t.Run("execute and record values", func(t *testing.T) {
		// Create a generator that yields a few values
		genFunc := func(yield func(int64) bool) {
			for i := 0; i < 5; i++ {
				if !yield(int64(i)) {
					return
				}
			}
		}

		var recordedValues []int64
		var mu sync.Mutex

		recorder := func(ctx context.Context, val int64) {
			mu.Lock()
			defer mu.Unlock()
			recordedValues = append(recordedValues, val)
		}

		task := &metricTask[int64]{
			taskName:    "test-task",
			genInterval: 1 * time.Millisecond,
			genIter:     generators.ValueGenerator[int64](genFunc),
			recorder:    recorder,
		}

		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()

		err := task.Execute(ctx)
		require.NoError(t, err)

		mu.Lock()
		defer mu.Unlock()
		assert.Len(t, recordedValues, 5)
		assert.Equal(t, []int64{0, 1, 2, 3, 4}, recordedValues)
	})

	t.Run("stop on context cancellation", func(t *testing.T) {
		// Infinite generator
		genFunc := func(yield func(int64) bool) {
			i := 0
			for {
				if !yield(int64(i)) {
					return
				}
				i++
			}
		}

		recorder := func(_ context.Context, _ int64) {}

		task := &metricTask[int64]{
			taskName:    "infinite-task",
			genInterval: 10 * time.Millisecond,
			genIter:     generators.ValueGenerator[int64](genFunc),
			recorder:    recorder,
		}

		ctx, cancel := context.WithCancel(context.Background())

		// Run in goroutine
		errChan := make(chan error)
		go func() {
			errChan <- task.Execute(ctx)
		}()

		// Let it run for a bit
		time.Sleep(50 * time.Millisecond)
		cancel()

		select {
		case err := <-errChan:
			assert.ErrorIs(t, err, context.Canceled)
		case <-time.After(1 * time.Second):
			t.Fatal("task did not stop after context cancellation")
		}
	})
}

func TestMetricTask_RecordedDataPointLogCorrelation(t *testing.T) {
	captureSlog := func(t *testing.T) *bytes.Buffer {
		t.Helper()

		var buf bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
		t.Cleanup(func() { slog.SetDefault(previous) })
		return &buf
	}

	oneValueGen := func(yield func(int64) bool) { yield(1) }
	noopRecorder := func(context.Context, int64) {}

	t.Run("span context option adds trace_id and span_id", func(t *testing.T) {
		buf := captureSlog(t)
		task := &metricTask[int64]{
			taskName:    "correlated",
			genInterval: time.Millisecond,
			genIter:     generators.ValueGenerator[int64](oneValueGen),
			recorder:    noopRecorder,
			spanContext: exemplarSpanContext(t, trace.FlagsSampled),
		}

		require.NoError(t, task.Execute(context.Background()))
		out := buf.String()
		assert.Contains(t, out, `msg="Recorded data point"`)
		assert.Contains(t, out, "trace_id=4bf92f3577b34da6a3ce929d0e0e4736")
		assert.Contains(t, out, "span_id=00f067aa0ba902b7")
	})

	t.Run("span context from caller context adds trace_id and span_id", func(t *testing.T) {
		buf := captureSlog(t)
		task := &metricTask[int64]{
			taskName:    "ctx-correlated",
			genInterval: time.Millisecond,
			genIter:     generators.ValueGenerator[int64](oneValueGen),
			recorder:    noopRecorder,
		}
		ctx := trace.ContextWithSpanContext(context.Background(), exemplarSpanContext(t, trace.FlagsSampled))

		require.NoError(t, task.Execute(ctx))
		out := buf.String()
		assert.Contains(t, out, `msg="Recorded data point"`)
		assert.Contains(t, out, "trace_id=4bf92f3577b34da6a3ce929d0e0e4736")
		assert.Contains(t, out, "span_id=00f067aa0ba902b7")
	})

	t.Run("without span context omits trace_id and span_id", func(t *testing.T) {
		buf := captureSlog(t)
		task := &metricTask[int64]{
			taskName:    "uncorrelated",
			genInterval: time.Millisecond,
			genIter:     generators.ValueGenerator[int64](oneValueGen),
			recorder:    noopRecorder,
		}

		require.NoError(t, task.Execute(context.Background()))
		out := buf.String()
		assert.Contains(t, out, `msg="Recorded data point"`)
		assert.NotContains(t, out, "trace_id=")
		assert.NotContains(t, out, "span_id=")
	})
}
