package logs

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
	"go.opentelemetry.io/otel/log/global"
	sdklog "go.opentelemetry.io/otel/sdk/log"
)

// slowLogExporter counts exported log records, taking long enough for a full queue to drop them.
type slowLogExporter struct {
	exported atomic.Int64
}

func (e *slowLogExporter) Export(_ context.Context, records []sdklog.Record) error {
	time.Sleep(10 * time.Millisecond)
	e.exported.Add(int64(len(records)))
	return nil
}

func (e *slowLogExporter) Shutdown(context.Context) error   { return nil }
func (e *slowLogExporter) ForceFlush(context.Context) error { return nil }

// flushLogProcessor records logs and counts ForceFlush calls on the processor.
type flushLogProcessor struct {
	recorder *recordProcessor
	flushes  int
	onFlush  func(context.Context) error
}

func (p *flushLogProcessor) Enabled(ctx context.Context, param sdklog.EnabledParameters) bool {
	return p.recorder.Enabled(ctx, param)
}

func (p *flushLogProcessor) OnEmit(ctx context.Context, r *sdklog.Record) error {
	return p.recorder.OnEmit(ctx, r)
}

func (p *flushLogProcessor) Shutdown(ctx context.Context) error { return p.recorder.Shutdown(ctx) }

func (p *flushLogProcessor) ForceFlush(ctx context.Context) error {
	p.flushes++
	if p.onFlush != nil {
		return p.onFlush(ctx)
	}
	return p.recorder.ForceFlush(ctx)
}

// useLogProcessor installs a global logger provider with processor and a fresh flusher.
func useLogProcessor(t *testing.T, processor sdklog.Processor) *sdklog.LoggerProvider {
	t.Helper()

	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(processor))
	previousProvider, previousFlusher := global.GetLoggerProvider(), flusher
	global.SetLoggerProvider(lp)
	flusher = &logFlusher{}
	t.Cleanup(func() {
		global.SetLoggerProvider(previousProvider)
		flusher = previousFlusher
		_ = lp.Shutdown(context.Background())
	})

	return lp
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func TestLogTaskDoesNotDropLogs(t *testing.T) {
	repeated, err := NewLogTask(*config.NewLogTask(config.WithLogCount(10000), config.WithLogRate(time.Nanosecond)))
	require.NoError(t, err)

	tasks := []runner.Task{repeated}
	for i := 0; i < 9; i++ {
		task, err := NewLogTask(*config.NewLogTask(config.WithLogCount(1000), config.WithLogRate(time.Nanosecond)))
		require.NoError(t, err)
		tasks = append(tasks, task)
	}

	exporter := &slowLogExporter{}
	lp := useLogProcessor(t, sdklog.NewBatchProcessor(exporter))

	require.NoError(t, executors.NewConcurrent(nil).Execute(context.Background(), tasks))
	require.NoError(t, lp.ForceFlush(context.Background()))
	assert.Equal(t, int64(10000+9*1000), exporter.exported.Load())
}

func TestLogFlusher(t *testing.T) {
	t.Run("small runs are not flushed", func(t *testing.T) {
		processor := &flushLogProcessor{recorder: &recordProcessor{}}
		useLogProcessor(t, processor)

		task, err := NewLogTask(*config.NewLogTask(config.WithLogCount(flushInterval), config.WithLogRate(time.Nanosecond)))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))
		assert.Len(t, processor.recorder.snapshot(), flushInterval)
		assert.Zero(t, processor.flushes)
	})

	t.Run("failed flush warns once and is retried later", func(t *testing.T) {
		logs := captureLogs(t)
		processor := &flushLogProcessor{
			recorder: &recordProcessor{},
			onFlush:  func(context.Context) error { return errors.New("collector unreachable") },
		}
		useLogProcessor(t, processor)

		task, err := NewLogTask(*config.NewLogTask(config.WithLogCount(4*flushInterval+1), config.WithLogRate(time.Nanosecond)))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))
		assert.Len(t, processor.recorder.snapshot(), 4*flushInterval+1, "logs are emitted anyway")
		assert.Equal(t, 1, processor.flushes)

		flusher.retryAt = time.Now()
		require.NoError(t, task.Execute(context.Background()))
		assert.Equal(t, 2, processor.flushes)
		assert.Equal(t, 1, strings.Count(logs.String(), "Failed to flush logs"))

		flusher.retryAt = time.Now()
		processor.onFlush = func(context.Context) error { return nil }
		require.NoError(t, task.Execute(context.Background()))
		assert.Greater(t, processor.flushes, 3, "periodic flushes resume once one succeeds")
	})

	t.Run("cancellation interrupts the flush and the task", func(t *testing.T) {
		logs := captureLogs(t)
		ctx, cancel := context.WithCancel(context.Background())
		processor := &flushLogProcessor{
			recorder: &recordProcessor{},
			onFlush: func(ctx context.Context) error {
				cancel()
				<-ctx.Done()
				return ctx.Err()
			},
		}
		useLogProcessor(t, processor)

		task, err := NewLogTask(*config.NewLogTask(config.WithLogCount(4*flushInterval+1), config.WithLogRate(time.Nanosecond)))
		require.NoError(t, err)
		assert.ErrorIs(t, task.Execute(ctx), context.Canceled)
		assert.Len(t, processor.recorder.snapshot(), flushInterval+1)
		assert.NotContains(t, logs.String(), "Failed to flush logs")
	})
}
