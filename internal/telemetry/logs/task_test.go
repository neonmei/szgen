package logs

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	otel_log "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	sdklog "go.opentelemetry.io/otel/sdk/log"
)

// recordProcessor captures emitted records synchronously from a real SDK LoggerProvider.
type recordProcessor struct {
	mu      sync.Mutex
	records []sdklog.Record
}

func (p *recordProcessor) Enabled(context.Context, sdklog.EnabledParameters) bool { return true }

func (p *recordProcessor) OnEmit(_ context.Context, record *sdklog.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.records = append(p.records, record.Clone())
	return nil
}

func (p *recordProcessor) Shutdown(context.Context) error   { return nil }
func (p *recordProcessor) ForceFlush(context.Context) error { return nil }

func (p *recordProcessor) snapshot() []sdklog.Record {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]sdklog.Record(nil), p.records...)
}

// recordLogs installs a real SDK logger provider backed by recorder as the global provider.
func recordLogs(t *testing.T) *recordProcessor {
	t.Helper()

	recorder := &recordProcessor{}
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(recorder))
	previous := global.GetLoggerProvider()
	global.SetLoggerProvider(lp)
	t.Cleanup(func() {
		global.SetLoggerProvider(previous)
		_ = lp.Shutdown(context.Background())
	})

	return recorder
}

func attributesOf(r sdklog.Record) map[string]otel_log.Value {
	attrs := make(map[string]otel_log.Value)
	r.WalkAttributes(func(kv otel_log.KeyValue) bool {
		attrs[kv.Key] = kv.Value
		return true
	})
	return attrs
}

func TestLogTask_Execute(t *testing.T) {
	t.Run("default record", func(t *testing.T) {
		recorder := recordLogs(t)
		task, err := NewLogTask(*config.NewLogTask())
		require.NoError(t, err)
		assert.Equal(t, consts.DefaultLogBody, task.Name())

		start := time.Now()
		require.NoError(t, task.Execute(context.Background()))

		records := recorder.snapshot()
		require.Len(t, records, 1)
		r := records[0]
		assert.Equal(t, consts.DefaultLogBody, r.Body().AsString())
		assert.Equal(t, otel_log.SeverityInfo, r.Severity())
		assert.Equal(t, "INFO", r.SeverityText())
		assert.False(t, r.Timestamp().Before(start))
		assert.False(t, r.Timestamp().After(time.Now()))
		assert.False(t, r.TraceID().IsValid(), "standalone logs have no trace id unless TRACEPARENT set it")
		assert.False(t, r.SpanID().IsValid())
		assert.Equal(t, consts.DefaultLoggerName, r.InstrumentationScope().Name)
	})

	t.Run("severity mapping and severity text", func(t *testing.T) {
		recorder := recordLogs(t)
		levels := []struct {
			name string
			sev  otel_log.Severity
		}{
			{consts.LogSeverityTrace, otel_log.SeverityTrace},
			{consts.LogSeverityDebug, otel_log.SeverityDebug},
			{consts.LogSeverityInfo, otel_log.SeverityInfo},
			{consts.LogSeverityWarn, otel_log.SeverityWarn},
			{consts.LogSeverityError, otel_log.SeverityError},
			{consts.LogSeverityFatal, otel_log.SeverityFatal},
		}
		for _, l := range levels {
			task, err := NewLogTask(*config.NewLogTask(config.WithLogSeverity(l.name)))
			require.NoError(t, err)
			require.NoError(t, task.Execute(context.Background()))
		}

		custom, err := NewLogTask(*config.NewLogTask(
			config.WithLogSeverity(consts.LogSeverityWarn),
			config.WithLogSeverityText("WARNING"),
		))
		require.NoError(t, err)
		require.NoError(t, custom.Execute(context.Background()))

		records := recorder.snapshot()
		require.Len(t, records, len(levels)+1)
		for i, l := range levels {
			assert.Equal(t, l.sev, records[i].Severity(), l.name)
		}
		assert.Equal(t, "TRACE", records[0].SeverityText())
		assert.Equal(t, "DEBUG", records[1].SeverityText())
		assert.Equal(t, "INFO", records[2].SeverityText())
		assert.Equal(t, "WARN", records[3].SeverityText())
		assert.Equal(t, "ERROR", records[4].SeverityText())
		assert.Equal(t, "FATAL", records[5].SeverityText())
		assert.Equal(t, otel_log.SeverityWarn, records[6].Severity())
		assert.Equal(t, "WARNING", records[6].SeverityText())
	})

	t.Run("attributes preserve types", func(t *testing.T) {
		recorder := recordLogs(t)
		task, err := NewLogTask(*config.NewLogTask(config.WithLogAttributes(map[string]any{
			"s": "text",
			"i": 42,
			"f": 3.5,
			"b": true,
		})))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		records := recorder.snapshot()
		require.Len(t, records, 1)
		attrs := attributesOf(records[0])
		assert.Equal(t, otel_log.StringValue("text"), attrs["s"])
		assert.Equal(t, otel_log.Int64Value(42), attrs["i"])
		assert.Equal(t, otel_log.Float64Value(3.5), attrs["f"])
		assert.Equal(t, otel_log.BoolValue(true), attrs["b"])
	})

	t.Run("correlated with trace and span context", func(t *testing.T) {
		recorder := recordLogs(t)
		task, err := NewLogTask(*config.NewLogTask(
			config.WithLogBody("inside span"),
			config.WithLogTraceID("4bf92f3577b34da6a3ce929d0e0e4736"),
			config.WithLogSpanID("00f067aa0ba902b7"),
			config.WithLogCount(3),
			config.WithLogRate(time.Millisecond),
		))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		records := recorder.snapshot()
		require.Len(t, records, 3, "first emission is immediate and count is respected")
		for _, r := range records {
			assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", r.TraceID().String())
			assert.Equal(t, "00f067aa0ba902b7", r.SpanID().String())
			assert.True(t, r.TraceFlags().IsSampled())
			assert.Equal(t, "inside span", r.Body().AsString())
		}
	})

	t.Run("repetition is spaced by rate", func(t *testing.T) {
		recorder := recordLogs(t)
		task, err := NewLogTask(*config.NewLogTask(config.WithLogCount(3), config.WithLogRate(20*time.Millisecond)))
		require.NoError(t, err)

		start := time.Now()
		require.NoError(t, task.Execute(context.Background()))
		assert.GreaterOrEqual(t, time.Since(start), 35*time.Millisecond)
		assert.Len(t, recorder.snapshot(), 3)
	})

	t.Run("cancellation stops repetition", func(t *testing.T) {
		recorder := recordLogs(t)
		task, err := NewLogTask(*config.NewLogTask(config.WithLogCount(20), config.WithLogRate(20*time.Millisecond)))
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)

		assert.ErrorIs(t, task.Execute(ctx), context.Canceled)
		n := len(recorder.snapshot())
		assert.Positive(t, n)
		assert.Less(t, n, 20)
	})

	t.Run("cancelled context emits nothing", func(t *testing.T) {
		recorder := recordLogs(t)
		task, err := NewLogTask(*config.NewLogTask())
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		assert.ErrorIs(t, task.Execute(ctx), context.Canceled)
		assert.Empty(t, recorder.snapshot())
	})

	t.Run("invalid config rejected", func(t *testing.T) {
		_, err := NewLogTask(config.LogTask{Severity: "nope", Count: 1, Rate: time.Second})
		assert.ErrorContains(t, err, "invalid log severity")
	})
}
