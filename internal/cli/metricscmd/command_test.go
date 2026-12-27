package metricscmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/neonmei/szgen/internal/app"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const invalidTraceparentMsg = `failed to build metric config: invalid TRACEPARENT "garbage": expected a W3C traceparent like 00-<32 hex>-<16 hex>-<2 hex>`

func TestLoadTask_Traceparent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	t.Run("valid sampled traceparent", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

		task, err := loadTask(newMetricTestCmd(t, "-n", "exemplar.metric"), consts.MetricTypeHistogram)
		require.NoError(t, err)
		assert.Equal(t, "exemplar.metric", task.Name())
	})

	t.Run("valid unsampled traceparent", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00")

		task, err := loadTask(newMetricTestCmd(t, "-n", "exemplar.metric"), consts.MetricTypeHistogram)
		require.NoError(t, err)
		require.NotNil(t, task)
	})

	t.Run("invalid traceparent", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "garbage")

		task, err := loadTask(newMetricTestCmd(t, "-n", "exemplar.metric"), consts.MetricTypeHistogram)
		assert.EqualError(t, err, invalidTraceparentMsg)
		assert.Nil(t, task)
	})
}

func TestMetricsCommandExecute(t *testing.T) {
	// A disabled SDK keeps the pipeline off the network; command wiring is what is under test here.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "szgen"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "szgen", "opentelemetry.yaml"), []byte("disabled: true\n"), 0o644))

	run := func(t *testing.T, args ...string) error {
		t.Helper()

		cmd := New(&app.Options{Version: "test"})
		cmd.SetArgs(append([]string{"histogram", "-c", "1", "-r", "1ms"}, args...))
		cmd.SilenceErrors = true
		cmd.SilenceUsage = true
		return cmd.Execute()
	}

	t.Run("emits with valid TRACEPARENT", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		assert.NoError(t, run(t))
	})

	t.Run("emits without TRACEPARENT", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "")
		assert.NoError(t, run(t))
	})

	t.Run("fails with invalid TRACEPARENT before running", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "garbage")
		assert.EqualError(t, run(t), invalidTraceparentMsg)
	})

	t.Run("generator errors keep the task 1 prefix", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "")
		assert.EqualError(t, run(t, "-g", "random", "-v", "0"),
			"failed to create task 1: create histogram iterator: random range bounds must differ, got 0 and 0")
	})
}
