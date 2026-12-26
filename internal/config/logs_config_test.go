package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSzgenYAML(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "szgen.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func TestLogsConfig_File(t *testing.T) {
	t.Run("loads log tasks with defaults overlaid", func(t *testing.T) {
		path := writeSzgenYAML(t, `
logs:
  tasks:
    - body: payment declined
      severity: error
      severity_text: ERR
      attributes:
        http.method: POST
        status: 500
        ratio: 1.5
        cached: false
      count: 3
      rate: 250ms
      trace_id: "4bf92f3577b34da6a3ce929d0e0e4736"
      span_id: "00f067aa0ba902b7"
    - body: defaults only
`)
		cfg, err := NewConfig(WithDefaultConfig("test"), WithSzgenConfigFile(path))
		require.NoError(t, err)
		require.NotNil(t, cfg.Logs)
		require.Len(t, cfg.Logs.Tasks, 2)
		require.NoError(t, cfg.Validate())

		first := cfg.Logs.Tasks[0]
		assert.Equal(t, "payment declined", first.Body)
		assert.Equal(t, consts.LogSeverityError, first.Severity)
		assert.Equal(t, "ERR", first.SeverityText)
		assert.Equal(t, map[string]any{
			"http.method": "POST",
			"status":      500,
			"ratio":       1.5,
			"cached":      false,
		}, first.Attributes)
		assert.Equal(t, 3, first.Count)
		assert.Equal(t, 250*time.Millisecond, first.Rate)
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", first.TraceID)
		assert.Equal(t, "00f067aa0ba902b7", first.SpanID)

		second := cfg.Logs.Tasks[1]
		assert.Equal(t, consts.DefaultLogSeverity, second.Severity)
		assert.Equal(t, consts.DefaultCount, second.Count)
		assert.Equal(t, consts.DefaultRate, second.Rate)
	})

	t.Run("unknown keys are rejected", func(t *testing.T) {
		for _, tt := range []struct {
			name, yaml, key string
		}{
			{name: "section typo", yaml: "log: {tasks: [{body: x}]}", key: "log"},
			{name: "tasks typo", yaml: "logs: {task: [{body: x}]}", key: "task"},
			{name: "task field typo", yaml: "logs: {tasks: [{boddy: x}]}", key: "boddy"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				_, err := NewConfig(WithDefaultConfig("test"), WithSzgenConfigFile(writeSzgenYAML(t, tt.yaml)))
				assert.ErrorContains(t, err, "field "+tt.key+" not found")
			})
		}
	})

	t.Run("integer rate is a decode error", func(t *testing.T) {
		_, err := NewConfig(WithDefaultConfig("test"), WithSzgenConfigFile(writeSzgenYAML(t, "logs: {tasks: [{rate: 5}]}\n")))
		assert.ErrorContains(t, err, "failed to unmarshal szgen config file")
	})

	t.Run("logs null clears the section", func(t *testing.T) {
		path := writeSzgenYAML(t, "logs: null\nmetrics: {tasks: [{name: ok.metric}]}\n")
		cfg, err := NewConfig(WithDefaultConfig("test"), WithSzgenConfigFile(path))
		require.NoError(t, err)
		assert.Nil(t, cfg.Logs)
		assert.NoError(t, cfg.Validate())
	})
}

func TestConfig_Validate_Logs(t *testing.T) {
	base := func() *Config {
		return &Config{
			Executor:      ExecutorConfig{Strategy: consts.ExecutorStrategySerial},
			OpenTelemetry: map[string]any{"file_format": "1.0"},
		}
	}

	t.Run("logs only is valid", func(t *testing.T) {
		cfg := base()
		cfg.Logs = &LogsConfig{Tasks: []LogTask{*NewLogTask()}}
		assert.NoError(t, cfg.Validate())
	})

	t.Run("empty log tasks do not satisfy the task count requirement", func(t *testing.T) {
		cfg := base()
		cfg.Logs = &LogsConfig{Tasks: []LogTask{}}
		assert.ErrorContains(t, cfg.Validate(), "no tasks defined")
	})

	t.Run("errors carry the zero-based log index", func(t *testing.T) {
		cfg := base()
		cfg.Logs = &LogsConfig{Tasks: []LogTask{
			*NewLogTask(),
			*NewLogTask(WithLogSeverity("loud")),
		}}
		assert.ErrorContains(t, cfg.Validate(), "log[1]: invalid log severity 'loud'")
	})

	t.Run("span id without trace id is rejected", func(t *testing.T) {
		cfg := base()
		cfg.Logs = &LogsConfig{Tasks: []LogTask{*NewLogTask(WithLogSpanID("00f067aa0ba902b7"))}}
		assert.ErrorContains(t, cfg.Validate(), "log[0]:")
		assert.ErrorContains(t, cfg.Validate(), "span id requires a trace id")
	})
}

func TestWithLogsConfig(t *testing.T) {
	lc := &LogsConfig{Tasks: []LogTask{*NewLogTask(WithLogBody("opt"))}}
	cfg, err := NewConfig(WithLogsConfig(lc))
	require.NoError(t, err)
	assert.Equal(t, lc, cfg.Logs)
}
