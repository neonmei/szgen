//go:build !linux

package tracescmd

import (
	"errors"

	"github.com/neonmei/szgen/internal/app"
	"github.com/spf13/cobra"
)

// execCommand returns a stub on non-Linux platforms: tracing a process tree needs ptrace,
// so the command stays discoverable in help but fails with an explanatory error.
func execCommand(*app.Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exec [flags] [--] <command> [args...]",
		Short: "Execute a command and trace its process tree (Linux only)",
		Long: `Execute a command and trace it and all its descendant processes using ptrace.
This command requires Linux and is not available on this platform.`,
		RunE: func(*cobra.Command, []string) error {
			return errors.New("traces exec requires Linux (ptrace)")
		},
	}

	// As on Linux, flags after the command name belong to the command: `traces exec ls -la`.
	cmd.Flags().SetInterspersed(false)

	return cmd
}
