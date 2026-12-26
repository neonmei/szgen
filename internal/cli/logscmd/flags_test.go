package logscmd

import (
	"os"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/app"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	testSpanID  = "00f067aa0ba902b7"
)

// TestMain clears the parent that the environment running the tests may have set.
func TestMain(m *testing.M) {
	_ = os.Unsetenv(consts.TraceparentEnv)
	m.Run()
}

// recordTestCmd parses args with the real record subcommand flags, without running the pipeline.
func recordTestCmd(t *testing.T, args ...string) *cobra.Command {
	t.Helper()

	cmd, flags, err := New(&app.Options{Version: "test"}).Find(append([]string{"record"}, args...))
	require.NoError(t, err)
	require.NoError(t, cmd.ParseFlags(flags))
	return cmd
}

func TestBuildLogTask(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		lt, err := buildLogTask(recordTestCmd(t))
		require.NoError(t, err)
		assert.Equal(t, consts.DefaultLogBody, lt.Body)
		assert.Equal(t, consts.DefaultLogSeverity, lt.Severity)
		assert.Empty(t, lt.SeverityText)
		assert.Equal(t, consts.DefaultCount, lt.Count)
		assert.Equal(t, consts.DefaultRate, lt.Rate)
		assert.Empty(t, lt.Attributes)
		assert.Empty(t, lt.TraceID)
		assert.Empty(t, lt.SpanID)
	})

	t.Run("explicit flags", func(t *testing.T) {
		lt, err := buildLogTask(recordTestCmd(t,
			"--body", "payment declined",
			"--severity", "error",
			"--severity-text", "ERR",
			"--attributes", "http.method=POST,order=42",
			"--count", "10",
			"--rate", "250ms",
		))
		require.NoError(t, err)
		assert.Equal(t, "payment declined", lt.Body)
		assert.Equal(t, consts.LogSeverityError, lt.Severity)
		assert.Equal(t, "ERR", lt.SeverityText)
		assert.Equal(t, map[string]any{"http.method": "POST", "order": "42"}, lt.Attributes)
		assert.Equal(t, 10, lt.Count)
		assert.Equal(t, 250*time.Millisecond, lt.Rate)
	})

	t.Run("TRACEPARENT sets trace and span ids", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-"+testTraceID+"-"+testSpanID+"-01")
		lt, err := buildLogTask(recordTestCmd(t))
		require.NoError(t, err)
		assert.Equal(t, testTraceID, lt.TraceID)
		assert.Equal(t, testSpanID, lt.SpanID)
	})

	t.Run("TRACEPARENT unsampled flag still yields sampled log correlation", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-"+testTraceID+"-"+testSpanID+"-00")
		lt, err := buildLogTask(recordTestCmd(t))
		require.NoError(t, err)
		assert.Equal(t, testTraceID, lt.TraceID)
		assert.Equal(t, testSpanID, lt.SpanID)
	})

	t.Run("invalid TRACEPARENT fails", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "garbage")
		_, err := buildLogTask(recordTestCmd(t))
		assert.ErrorContains(t, err, "invalid TRACEPARENT")
	})

	t.Run("invalid flags fail validation", func(t *testing.T) {
		for _, args := range [][]string{
			{"--severity", "verbose"},
			{"--count", "0"},
			{"--rate", "0"},
		} {
			_, err := buildLogTask(recordTestCmd(t, args...))
			assert.Error(t, err, args)
		}
	})
}
