package tracescmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/neonmei/szgen/internal/app"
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

// runTraces executes the traces command tree with args, capturing stdout.
func runTraces(t *testing.T, args ...string) (string, error) {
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

func TestTracesCommand(t *testing.T) {
	t.Run("bare traces shows help", func(t *testing.T) {
		out, err := runTraces(t)
		require.NoError(t, err)
		assert.Contains(t, out, "Available Commands")
	})
}

func TestSpanCommand(t *testing.T) {
	// A disabled SDK keeps the pipeline off the network; emission wiring is what is under test here.
	withGlobalOtelConfig(t, "disabled: true\n")

	t.Run("emits and prints json context", func(t *testing.T) {
		out, err := runTraces(t, "span", "--name", "checkout", "--duration", "1s", "-o", "json")
		require.NoError(t, err)

		var got map[string]string
		require.NoError(t, json.Unmarshal([]byte(out), &got))
		assert.Contains(t, got, "trace_id")
		assert.Contains(t, got, "span_id")
		assert.Contains(t, got, "traceparent")
	})

	t.Run("emits repeated spans", func(t *testing.T) {
		out, err := runTraces(t, "span", "--name", "job", "--count", "3", "--rate", "1ms", "-o", "quiet")
		require.NoError(t, err)
		assert.Empty(t, out)
	})

	t.Run("invalid flags fail before emitting", func(t *testing.T) {
		_, err := runTraces(t, "span", "--kind", "invalid")
		assert.ErrorContains(t, err, "failed to build span config")
	})

	t.Run("invalid global otelconf fails load", func(t *testing.T) {
		withGlobalOtelConfig(t, "invalid: yaml: content: :")
		_, err := runTraces(t, "span")
		assert.ErrorContains(t, err, "failed to unmarshal otelconf file")
	})

	t.Run("invalid otelconf schema fails execute", func(t *testing.T) {
		withGlobalOtelConfig(t, "disabled: \"not-a-bool\"\n")
		_, err := runTraces(t, "span")
		assert.ErrorContains(t, err, "invalid configuration")
	})
}
