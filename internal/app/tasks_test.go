package app

import (
	"context"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildTasks(t *testing.T) {
	t.Run("metrics only", func(t *testing.T) {
		cfg := &config.Config{
			Metrics: &config.MetricsConfig{Tasks: []config.MetricTask{*config.NewMetricTask()}},
		}
		tasks, err := buildTasks(context.Background(), cfg)
		require.NoError(t, err)
		assert.Len(t, tasks, 1)
	})

	t.Run("trace task creation error", func(t *testing.T) {
		cfg := &config.Config{
			Traces: &config.TracesConfig{Tasks: []config.SpanTask{{Name: ""}}},
		}
		_, err := buildTasks(context.Background(), cfg)
		assert.ErrorContains(t, err, "failed to create task 1")
	})

	t.Run("logs only", func(t *testing.T) {
		cfg := &config.Config{
			Logs: &config.LogsConfig{Tasks: []config.LogTask{*config.NewLogTask(config.WithLogBody("from config"))}},
		}
		tasks, err := buildTasks(context.Background(), cfg)
		require.NoError(t, err)
		require.Len(t, tasks, 1)
		assert.Equal(t, "from config", tasks[0].Name())
	})

	t.Run("logs are appended after metrics and traces", func(t *testing.T) {
		cfg := &config.Config{
			Metrics: &config.MetricsConfig{Tasks: []config.MetricTask{*config.NewMetricTask()}},
			Traces:  &config.TracesConfig{Tasks: []config.SpanTask{*config.NewSpanTask(config.WithSpanName("root"))}},
			Logs:    &config.LogsConfig{Tasks: []config.LogTask{*config.NewLogTask(config.WithLogBody("last"))}},
		}
		tasks, err := buildTasks(context.Background(), cfg)
		require.NoError(t, err)
		require.Len(t, tasks, 3)
		assert.Equal(t, "last", tasks[2].Name())
	})

	t.Run("log task creation error", func(t *testing.T) {
		cfg := &config.Config{
			Logs: &config.LogsConfig{Tasks: []config.LogTask{{Severity: "not-a-severity", Count: 1, Rate: time.Second}}},
		}
		_, err := buildTasks(context.Background(), cfg)
		assert.ErrorContains(t, err, "failed to create task 1")
	})
}
