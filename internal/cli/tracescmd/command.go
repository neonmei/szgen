// Package tracescmd implements the `szgen traces` command tree.
package tracescmd

import (
	"fmt"

	"github.com/neonmei/szgen/internal/app"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/neonmei/szgen/internal/telemetry/traces"
	"github.com/spf13/cobra"
)

// New returns the `traces` command with one subcommand per emission mode.
func New(opts *app.Options) *cobra.Command {
	tracesCmd := &cobra.Command{
		Use:     "traces",
		Aliases: []string{"t"},
		Short:   "Generate OpenTelemetry traces",
		Long:    `Generate synthetic OpenTelemetry spans for testing, development, and demonstration purposes.`,
		// Reject unknown subcommands instead of silently printing help.
		// The parent must be runnable for Args validation to run; with no args it shows help.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	spanCmd := &cobra.Command{
		Use:     "span",
		Aliases: []string{"s"},
		Short:   "Emit synthetic spans",
		Long: `Emit a synthetic span. The span starts now and ends --duration later using synthetic
timestamps, so a single emission returns immediately. With --count greater than 1 the span is
emitted repeatedly, spaced by --rate, each time in a new trace unless --trace-id or TRACEPARENT
is set.

The parent trace and span are taken from --trace-id/--parent-span-id, falling back to the
W3C TRACEPARENT environment variable, or a new root trace when neither is set. After flushing,
the emitted span's context is printed to stdout so commands can be chained into one trace;
with --count greater than 1, the printed context is the last emitted span.`,
		Example: `  szgen traces span --name checkout --duration 30s --kind server
  export TRACEPARENT=$(szgen traces span --name checkout --duration 30s)
  szgen traces span --name db.query --duration 2s --attributes db.system=postgresql
  szgen traces span --name load --count 100 --rate 100ms`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			output, _ := cmd.Flags().GetString("output")
			if err := validateOutput(output); err != nil {
				return err
			}

			task, err := loadTask(cmd)
			if err != nil {
				return err
			}

			cfg, err := app.Load(*opts)
			if err != nil {
				return err
			}

			if err := app.ExecuteTasks(cfg, task); err != nil {
				return err
			}

			return writeOutput(cmd.OutOrStdout(), task.SpanContext(), output)
		},
	}

	spanCmd.Flags().StringP("name", "n", consts.DefaultSpanName, "Span name")
	spanCmd.Flags().DurationP("duration", "d", consts.DefaultSpanDuration, "Span duration, with synthetic timestamps (no waiting)")
	spanCmd.Flags().IntP("count", "c", consts.DefaultCount, "Number of times to emit the span")
	spanCmd.Flags().DurationP("rate", "r", consts.DefaultRate, "Time interval between emissions")
	spanCmd.Flags().StringToStringP("attributes", "a", nil, "Comma-separated key=value pairs")
	spanCmd.Flags().StringP("kind", "k", consts.DefaultSpanKind, "Span kind (internal, server, client, producer, consumer)")
	spanCmd.Flags().String("status", consts.DefaultSpanStatus, "Span status (unset, ok, error)")
	spanCmd.Flags().String("status-description", "", "Status description, only valid with --status error")
	spanCmd.Flags().String("trace-id", "", "Trace ID (32 hex characters) to emit into, overrides TRACEPARENT")
	spanCmd.Flags().String("parent-span-id", "", "Parent span ID (16 hex characters), overrides TRACEPARENT")
	spanCmd.Flags().StringP("output", "o", consts.DefaultOutputFormat, "Stdout output after emitting (traceparent, json, shell, quiet)")

	tracesCmd.AddCommand(spanCmd, execCommand(opts))

	return tracesCmd
}

// loadTask builds a span task from the flags and the environment.
func loadTask(cmd *cobra.Command) (*traces.SpanTask, error) {
	st, err := buildSpanTask(cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to build span config: %w", err)
	}

	return traces.NewSpanTask(*st)
}
