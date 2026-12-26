package logscmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/neonmei/szgen/internal/app"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withGlobalOtelConfig points the global otelconf file at content, so tests do not depend on the user's file.
func withGlobalOtelConfig(t *testing.T, content string) {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "szgen"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "szgen", "opentelemetry.yaml"), []byte(content), 0o644))
}

// runLogs executes the logs command tree with args, capturing stdout.
func runLogs(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer
	cmd := New(&app.Options{Version: "test"})
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true

	err := cmd.Execute()
	return out.String(), err
}

func TestLogsCommand(t *testing.T) {
	t.Run("bare logs shows help", func(t *testing.T) {
		out, err := runLogs(t)
		require.NoError(t, err)
		assert.Contains(t, out, "Available Commands")
		assert.Contains(t, out, "record")
	})

	t.Run("unknown subcommand is rejected", func(t *testing.T) {
		_, err := runLogs(t, "bogus")
		assert.ErrorContains(t, err, "unknown command")
	})

	t.Run("old subcommand names are not accepted", func(t *testing.T) {
		for _, old := range []string{"emit", "write", "echo"} {
			_, err := runLogs(t, old)
			assert.ErrorContains(t, err, "unknown command")
		}
	})

	t.Run("subcommand and aliases resolve", func(t *testing.T) {
		for _, alias := range []string{"record", "r"} {
			cmd, _, err := New(&app.Options{Version: "test"}).Find([]string{alias})
			require.NoError(t, err)
			assert.Equal(t, "record", cmd.Name())
		}
	})
}

func TestRecordCommand(t *testing.T) {
	// A disabled SDK keeps the pipeline off the network; emission wiring is what is under test here.
	withGlobalOtelConfig(t, "disabled: true\n")
	t.Setenv(consts.TraceparentEnv, "")

	t.Run("emits without writing to stdout", func(t *testing.T) {
		out, err := runLogs(t, "record", "--body", "hello", "--severity", "info")
		require.NoError(t, err)
		assert.Empty(t, out)
	})

	t.Run("emits repeated correlated logs", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-"+testTraceID+"-"+testSpanID+"-01")
		out, err := runLogs(t, "record", "-b", "inside trace", "-s", "warn", "-c", "3", "-r", "1ms", "-a", "k=v")
		require.NoError(t, err)
		assert.Empty(t, out)
	})

	t.Run("invalid flags fail before emitting", func(t *testing.T) {
		_, err := runLogs(t, "record", "--severity", "invalid")
		assert.ErrorContains(t, err, "failed to build log config")

		_, err = runLogs(t, "record", "--count", "0")
		assert.ErrorContains(t, err, "failed to build log config")
	})

	t.Run("invalid global otelconf fails load", func(t *testing.T) {
		withGlobalOtelConfig(t, "invalid: yaml: content: :")
		_, err := runLogs(t, "record")
		assert.ErrorContains(t, err, "failed to unmarshal otelconf file")
	})

	t.Run("invalid otelconf schema fails execute", func(t *testing.T) {
		withGlobalOtelConfig(t, "disabled: \"not-a-bool\"\n")
		_, err := runLogs(t, "record")
		assert.ErrorContains(t, err, "invalid configuration")
	})
}
