package config

import (
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestNewLogTask(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		lt := NewLogTask()
		assert.Equal(t, consts.DefaultLogBody, lt.Body)
		assert.Equal(t, consts.DefaultLogSeverity, lt.Severity)
		assert.Empty(t, lt.SeverityText)
		assert.Equal(t, consts.DefaultCount, lt.Count)
		assert.Equal(t, consts.DefaultRate, lt.Rate)
		assert.Empty(t, lt.Attributes)
		assert.Empty(t, lt.TraceID)
		assert.Empty(t, lt.SpanID)
	})

	t.Run("with options", func(t *testing.T) {
		lt := NewLogTask(
			WithLogBody("payment declined"),
			WithLogSeverity(consts.LogSeverityError),
			WithLogSeverityText("ERROR"),
			WithLogAttributes(map[string]any{"order.id": "abc"}),
			WithLogTraceID("4bf92f3577b34da6a3ce929d0e0e4736"),
			WithLogSpanID("00f067aa0ba902b7"),
			WithLogCount(5),
			WithLogRate(100*time.Millisecond),
		)
		assert.Equal(t, "payment declined", lt.Body)
		assert.Equal(t, consts.LogSeverityError, lt.Severity)
		assert.Equal(t, "ERROR", lt.SeverityText)
		assert.Equal(t, map[string]any{"order.id": "abc"}, lt.Attributes)
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", lt.TraceID)
		assert.Equal(t, "00f067aa0ba902b7", lt.SpanID)
		assert.Equal(t, 5, lt.Count)
		assert.Equal(t, 100*time.Millisecond, lt.Rate)
	})
}

func TestLogTask_Validate(t *testing.T) {
	t.Run("canonical severities", func(t *testing.T) {
		for _, sev := range []string{
			consts.LogSeverityTrace, consts.LogSeverityDebug, consts.LogSeverityInfo,
			consts.LogSeverityWarn, consts.LogSeverityError, consts.LogSeverityFatal,
		} {
			lt := NewLogTask(WithLogSeverity(sev))
			assert.NoError(t, lt.Validate(), sev)
		}
	})

	t.Run("trace context", func(t *testing.T) {
		lt := NewLogTask(
			WithLogTraceID("4bf92f3577b34da6a3ce929d0e0e4736"),
			WithLogSpanID("00f067aa0ba902b7"),
		)
		assert.NoError(t, lt.Validate())
	})

	for _, tc := range []struct {
		name    string
		task    LogTask
		wantErr string
	}{
		{name: "unknown severity", task: *NewLogTask(WithLogSeverity("verbose")), wantErr: "invalid log severity 'verbose'"},
		{name: "empty severity", task: *NewLogTask(WithLogSeverity("")), wantErr: "invalid log severity"},
		{name: "zero count", task: *NewLogTask(WithLogCount(0)), wantErr: "count must be positive"},
		{name: "negative count", task: *NewLogTask(WithLogCount(-1)), wantErr: "count must be positive"},
		{name: "zero rate", task: *NewLogTask(WithLogRate(0)), wantErr: "rate must be positive"},
		{name: "negative rate", task: *NewLogTask(WithLogRate(-time.Second)), wantErr: "rate must be positive"},
		{name: "bad trace id", task: *NewLogTask(WithLogTraceID("xyz")), wantErr: "invalid trace id"},
		{name: "bad span id", task: *NewLogTask(WithLogSpanID("xyz")), wantErr: "invalid span id"},
		{name: "span id without trace id", task: *NewLogTask(WithLogSpanID("00f067aa0ba902b7")), wantErr: "span id requires a trace id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.task.Validate()
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestLogTask_UnmarshalYAML(t *testing.T) {
	t.Run("defaults are overlaid by present keys", func(t *testing.T) {
		var lt LogTask
		require.NoError(t, yaml.Unmarshal([]byte("body: hello\nseverity: warn\n"), &lt))
		assert.Equal(t, "hello", lt.Body)
		assert.Equal(t, consts.LogSeverityWarn, lt.Severity)
		assert.Equal(t, consts.DefaultCount, lt.Count)
		assert.Equal(t, consts.DefaultRate, lt.Rate)
	})

	t.Run("integer rate is a decode error", func(t *testing.T) {
		var lt LogTask
		assert.Error(t, yaml.Unmarshal([]byte("body: hello\nrate: 5\n"), &lt))
	})
}
