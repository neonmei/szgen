package tracescmd

import (
	"errors"
	"syscall"
	"testing"

	"github.com/neonmei/szgen/internal/app"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecCommand(t *testing.T) {
	withGlobalOtelConfig(t, "disabled: true\n")

	run := func(t *testing.T, args ...string) error {
		t.Helper()

		cmd := New(&app.Options{Version: "test"})
		cmd.SetArgs(append([]string{"exec"}, args...))
		cmd.SilenceErrors = true
		cmd.SilenceUsage = true

		err := cmd.Execute()
		if errors.Is(err, syscall.EPERM) {
			t.Skip("ptrace is not permitted in this environment")
		}
		return err
	}

	t.Run("traces a command", func(t *testing.T) {
		require.NoError(t, run(t, "true"))
	})

	t.Run("joins the traceparent trace", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		require.NoError(t, run(t, "true"))
	})

	t.Run("invalid traceparent", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "garbage")
		assert.ErrorContains(t, run(t, "true"), "invalid TRACEPARENT")
	})

	t.Run("unknown command", func(t *testing.T) {
		assert.ErrorContains(t, run(t, "szgen-no-such-command"), "executable file not found")
	})

	t.Run("invalid global otelconf fails load", func(t *testing.T) {
		withGlobalOtelConfig(t, "invalid: yaml: content: :")
		assert.ErrorContains(t, run(t, "true"), "failed to unmarshal otelconf file")
	})

	t.Run("exit code is propagated", func(t *testing.T) {
		err := run(t, "sh", "-c", "exit 3")
		var exitErr interface{ ExitCode() int }
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 3, exitErr.ExitCode())
	})
}
