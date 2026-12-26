// Package logscmd implements the `szgen logs` command tree.
package logscmd

import (
	"fmt"

	"github.com/neonmei/szgen/internal/app"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/neonmei/szgen/internal/telemetry/logs"
	"github.com/spf13/cobra"
)

// New returns the `logs` command with the `record` subcommand.
func New(opts *app.Options) *cobra.Command {
	logsCmd := &cobra.Command{
		Use:     "logs",
		Aliases: []string{"l"},
		Short:   "Generate OpenTelemetry logs",
		Long:    `Generate synthetic OpenTelemetry log records for testing, development, and demonstration purposes.`,
		// Reject unknown subcommands instead of silently printing help.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	recordCmd := &cobra.Command{
		Use:     "record",
		Aliases: []string{"r"},
		Short:   "Record synthetic log records",
		Long: `Emit a synthetic OpenTelemetry log record. With --count greater than 1 the record
is emitted repeatedly, spaced by --rate; the first emission is immediate.

When the W3C TRACEPARENT environment variable is set (for example exported from
szgen traces span), every emitted log record is correlated with that trace and span.`,
		Example: `  szgen logs record --body "payment declined" --severity error
  szgen l r -b "request started" -s info -a http.method=GET
  export TRACEPARENT=$(szgen traces span --name checkout --duration 30s)
  szgen logs record --body "checkout started"`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			task, err := loadTask(cmd)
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

	recordCmd.Flags().StringP("body", "b", consts.DefaultLogBody, "Log record body")
	recordCmd.Flags().StringP("severity", "s", consts.DefaultLogSeverity, "Log severity (trace, debug, info, warn, error, fatal)")
	recordCmd.Flags().String("severity-text", "", "Severity text override (default: uppercase severity)")
	recordCmd.Flags().StringToStringP("attributes", "a", nil, "Comma-separated key=value pairs")
	recordCmd.Flags().IntP("count", "c", consts.DefaultCount, "Number of log records to emit")
	recordCmd.Flags().DurationP("rate", "r", consts.DefaultRate, "Time interval between emissions")

	logsCmd.AddCommand(recordCmd)

	return logsCmd
}

// loadTask builds a log task from the flags and the environment.
func loadTask(cmd *cobra.Command) (*logs.LogTask, error) {
	lt, err := buildLogTask(cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to build log config: %w", err)
	}

	return logs.NewLogTask(*lt)
}
