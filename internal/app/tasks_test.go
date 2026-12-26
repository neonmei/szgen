package app

import (
	"context"
	"testing"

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
}
