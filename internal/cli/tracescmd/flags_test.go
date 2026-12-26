package tracescmd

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

// spanTestCmd parses args with the real span subcommand flags, without running the pipeline.
func spanTestCmd(t *testing.T, args ...string) *cobra.Command {
	t.Helper()

	cmd, flags, err := New(&app.Options{Version: "test"}).Find(append([]string{"span"}, args...))
	require.NoError(t, err)
	require.NoError(t, cmd.ParseFlags(flags))
	return cmd
}

func TestBuildSpanTask(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		st, err := buildSpanTask(spanTestCmd(t))
		require.NoError(t, err)
		assert.Equal(t, consts.DefaultSpanName, st.Name)
		assert.Equal(t, consts.DefaultSpanKind, st.Kind)
		assert.Equal(t, consts.DefaultSpanStatus, st.Status)
		assert.Zero(t, st.Duration)
		assert.Equal(t, consts.DefaultCount, st.Count)
		assert.Equal(t, consts.DefaultRate, st.Rate)
		assert.Empty(t, st.TraceID)
		assert.Empty(t, st.ParentSpanID)
	})

	t.Run("count and rate", func(t *testing.T) {
		st, err := buildSpanTask(spanTestCmd(t, "--count", "10", "--rate", "100ms"))
		require.NoError(t, err)
		assert.Equal(t, 10, st.Count)
		assert.Equal(t, 100*time.Millisecond, st.Rate)
	})

	t.Run("flags", func(t *testing.T) {
		cmd := spanTestCmd(t,
			"--name", "checkout",
			"--duration", "30s",
			"--kind", "server",
			"--status", "error",
			"--status-description", "payment declined",
			"-a", "http.method=POST,http.route=/checkout",
		)

		st, err := buildSpanTask(cmd)
		require.NoError(t, err)
		assert.Equal(t, "checkout", st.Name)
		assert.Equal(t, 30*time.Second, st.Duration)
		assert.Equal(t, consts.SpanKindServer, st.Kind)
		assert.Equal(t, consts.SpanStatusError, st.Status)
		assert.Equal(t, "payment declined", st.StatusDescription)
		assert.Equal(t, map[string]any{"http.method": "POST", "http.route": "/checkout"}, st.Attributes)
	})

	t.Run("invalid flags", func(t *testing.T) {
		for _, args := range [][]string{
			{"--kind", "invalid"},
			{"--duration", "-1s"},
			{"--count", "0"},
			{"--rate", "0"},
			{"--status-description", "boom"},
			{"--parent-span-id", testSpanID},
		} {
			_, err := buildSpanTask(spanTestCmd(t, args...))
			assert.Error(t, err, args)
		}
	})
}

func TestResolveParent(t *testing.T) {
	t.Run("traceparent env", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-"+testTraceID+"-"+testSpanID+"-01")

		st, err := buildSpanTask(spanTestCmd(t))
		require.NoError(t, err)
		assert.Equal(t, testTraceID, st.TraceID)
		assert.Equal(t, testSpanID, st.ParentSpanID)
	})

	t.Run("flags override env", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-"+testTraceID+"-"+testSpanID+"-01")
		otherTraceID := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		otherSpanID := "bbbbbbbbbbbbbbbb"

		cmd := spanTestCmd(t, "--trace-id", otherTraceID, "--parent-span-id", otherSpanID)
		st, err := buildSpanTask(cmd)
		require.NoError(t, err)
		assert.Equal(t, otherTraceID, st.TraceID)
		assert.Equal(t, otherSpanID, st.ParentSpanID)
	})

	t.Run("different trace drops the env parent", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-"+testTraceID+"-"+testSpanID+"-01")
		otherTraceID := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

		st, err := buildSpanTask(spanTestCmd(t, "--trace-id", otherTraceID))
		require.NoError(t, err)
		assert.Equal(t, otherTraceID, st.TraceID)
		assert.Empty(t, st.ParentSpanID)
	})

	t.Run("same trace keeps the env parent", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-"+testTraceID+"-"+testSpanID+"-01")

		st, err := buildSpanTask(spanTestCmd(t, "--trace-id", testTraceID))
		require.NoError(t, err)
		assert.Equal(t, testTraceID, st.TraceID)
		assert.Equal(t, testSpanID, st.ParentSpanID)
	})

	t.Run("invalid env", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "not-a-traceparent")

		_, err := buildSpanTask(spanTestCmd(t))
		assert.ErrorContains(t, err, "invalid TRACEPARENT")
	})

	t.Run("invalid flag ids", func(t *testing.T) {
		_, err := buildSpanTask(spanTestCmd(t, "--trace-id", "not-hex"))
		assert.ErrorContains(t, err, "invalid --trace-id")

		_, err = buildSpanTask(spanTestCmd(t, "--trace-id", testTraceID, "--parent-span-id", "not-hex"))
		assert.ErrorContains(t, err, "invalid --parent-span-id")
	})
}

func TestNew(t *testing.T) {
	// Keep the user's global otelconf file out of the loaded configuration.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	opts := &app.Options{Version: "test"}

	t.Run("span subcommand and alias", func(t *testing.T) {
		for _, alias := range []string{"span", "s"} {
			cmd, _, err := New(opts).Find([]string{alias})
			require.NoError(t, err)
			assert.Equal(t, "span", cmd.Name())
		}
	})

	t.Run("exec subcommand exists on every platform", func(t *testing.T) {
		cmd, _, err := New(opts).Find([]string{"exec"})
		require.NoError(t, err)
		assert.Equal(t, "exec", cmd.Name())
	})

	t.Run("invalid output fails before emitting", func(t *testing.T) {
		cmd := New(opts)
		cmd.SetArgs([]string{"span", "--output", "invalid"})
		cmd.SilenceErrors = true
		cmd.SilenceUsage = true

		err := cmd.Execute()
		assert.ErrorContains(t, err, "invalid output format")
	})
}
