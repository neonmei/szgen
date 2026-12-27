package metrics

import (
	"context"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/neonmei/szgen/internal/telemetry/metrics/generators"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/trace"
)

func installMeterProvider(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()

	t.Setenv("OTEL_METRICS_EXEMPLAR_FILTER", "trace_based")
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		otel.SetMeterProvider(previous)
		_ = mp.Shutdown(context.Background())
	})

	return reader
}

func collectedInt64Exemplars(t *testing.T, reader *sdkmetric.ManualReader) []metricdata.Exemplar[int64] {
	t.Helper()

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	var exemplars []metricdata.Exemplar[int64]
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			switch data := m.Data.(type) {
			case metricdata.Sum[int64]:
				for _, dp := range data.DataPoints {
					exemplars = append(exemplars, dp.Exemplars...)
				}
			case metricdata.Gauge[int64]:
				for _, dp := range data.DataPoints {
					exemplars = append(exemplars, dp.Exemplars...)
				}
			case metricdata.Histogram[int64]:
				for _, dp := range data.DataPoints {
					exemplars = append(exemplars, dp.Exemplars...)
				}
			}
		}
	}

	return exemplars
}

func exemplarSpanContext(t *testing.T, flags trace.TraceFlags) trace.SpanContext {
	t.Helper()

	tid, err := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	require.NoError(t, err)
	sid, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)

	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: flags,
	})
}

func TestMetricTask_Exemplars(t *testing.T) {
	t.Run("sampled span context adds exemplars for all kinds", func(t *testing.T) {
		for _, kind := range []string{consts.MetricTypeCounter, consts.MetricTypeGauge, consts.MetricTypeHistogram, consts.MetricTypeUpDownCounter} {
			t.Run(kind, func(t *testing.T) {
				t.Setenv(consts.TraceparentEnv, "")
				reader := installMeterProvider(t)

				cfg := config.NewMetricTask(
					config.WithName("test.exemplar"),
					config.WithKind(kind),
					config.WithType(consts.ValueTypeInt64),
					config.WithRate(time.Millisecond),
					config.WithCount(2),
				)
				task, err := NewTask(context.Background(), *cfg, WithSpanContext(exemplarSpanContext(t, trace.FlagsSampled)))
				require.NoError(t, err)
				require.NoError(t, task.Execute(context.Background()))

				ex := collectedInt64Exemplars(t, reader)
				require.NotEmpty(t, ex)
				for _, e := range ex {
					assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", trace.TraceID(e.TraceID).String())
					assert.Equal(t, "00f067aa0ba902b7", trace.SpanID(e.SpanID).String())
				}
			})
		}
	})

	t.Run("unsampled span context produces no exemplars under trace_based filter", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "")
		reader := installMeterProvider(t)

		cfg := config.NewMetricTask(
			config.WithName("test.exemplar.unsampled"),
			config.WithKind(consts.MetricTypeHistogram),
			config.WithType(consts.ValueTypeInt64),
			config.WithRate(time.Millisecond),
			config.WithCount(2),
		)
		task, err := NewTask(context.Background(), *cfg, WithSpanContext(exemplarSpanContext(t, 0)))
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		assert.Empty(t, collectedInt64Exemplars(t, reader))
	})

	t.Run("no span context ignores ambient TRACEPARENT", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		reader := installMeterProvider(t)

		cfg := config.NewMetricTask(
			config.WithName("test.exemplar.no_option"),
			config.WithKind(consts.MetricTypeHistogram),
			config.WithType(consts.ValueTypeInt64),
			config.WithRate(time.Millisecond),
			config.WithCount(2),
		)
		task, err := NewTask(context.Background(), *cfg)
		require.NoError(t, err)
		require.NoError(t, task.Execute(context.Background()))

		assert.Empty(t, collectedInt64Exemplars(t, reader))
	})

	t.Run("cancellation still works with span context", func(t *testing.T) {
		genFunc := func(yield func(int64) bool) {
			for yield(1) {
			}
		}
		task := &metricTask[int64]{
			taskName:    "cancel-with-sc",
			genInterval: time.Millisecond,
			genIter:     generators.ValueGenerator[int64](genFunc),
			recorder:    func(context.Context, int64) {},
			spanContext: exemplarSpanContext(t, trace.FlagsSampled),
		}

		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(5*time.Millisecond, cancel)

		assert.ErrorIs(t, task.Execute(ctx), context.Canceled)
	})
}
