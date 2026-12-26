package metrics

import (
	"context"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewTask exercises the instrument construction path (newInstrument and the recorders),
// recording against the global noop meter so no SDK is required.
func TestNewTask(t *testing.T) {
	kinds := []string{consts.MetricTypeCounter, consts.MetricTypeGauge, consts.MetricTypeHistogram, consts.MetricTypeUpDownCounter}
	types := []string{consts.ValueTypeInt64, consts.ValueTypeFloat64}

	for _, kind := range kinds {
		for _, valueType := range types {
			t.Run(kind+"/"+valueType, func(t *testing.T) {
				cfg := config.NewMetricTask(
					config.WithName("test.metric"),
					config.WithKind(kind),
					config.WithType(valueType),
					config.WithRate(time.Millisecond),
					config.WithCount(2),
					config.WithMetricAttributes(map[string]any{"env": "test"}),
				)
				task, err := NewTask(context.Background(), *cfg)
				require.NoError(t, err)
				assert.Equal(t, "test.metric", task.Name())

				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				require.NoError(t, task.Execute(ctx))
			})
		}
	}

	t.Run("invalid config", func(t *testing.T) {
		_, err := NewTask(context.Background(), config.MetricTask{})
		assert.Error(t, err)
	})

	t.Run("unsupported type", func(t *testing.T) {
		cfg := config.NewMetricTask(config.WithType("invalid"))
		_, err := NewTask(context.Background(), *cfg)
		assert.Error(t, err)
	})
}
