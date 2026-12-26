package tracescmd

import (
	"github.com/neonmei/szgen/internal/app"
	"github.com/neonmei/szgen/internal/telemetry/traces"
	"github.com/spf13/cobra"
)

// execCommand returns the `exec` subcommand, which runs a command and traces its process tree.
func execCommand(opts *app.Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exec [flags] [--] <command> [args...]",
		Short: "Execute a command and trace its process tree (Linux only)",
		Long: `Execute a command and trace it and all its descendant processes using ptrace.
Each process becomes a span, parented to the span of the process that forked it, from its start
to its exit, with its pid, executable, command line and exit code as attributes.
When TRACEPARENT is set, the process tree is attached to that trace instead of starting a new one.
szgen exits with the exit code of the command.`,
		Example: `  szgen traces exec -- make -j4
  szgen --log-level debug traces exec sh -c 'ls | wc -l'
  export TRACEPARENT=$(szgen traces span --name build --duration 10m)
  szgen traces exec -- make -j4`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			traceID, parentSpanID, err := traces.ParentFromEnv()
			if err != nil {
				return err
			}

			task, err := traces.NewExecTask(args, traceID, parentSpanID)
			if err != nil {
				return err
			}

			cfg, err := app.Load(*opts)
			if err != nil {
				return err
			}

			return app.ExecuteTasks(cfg, task)
		},
	}

	// Flags after the command name belong to the command: `traces exec ls -la`.
	cmd.Flags().SetInterspersed(false)

	return cmd
}
