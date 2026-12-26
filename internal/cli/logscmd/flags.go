package logscmd

import (
	"log/slog"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/telemetry/traces"
	"github.com/spf13/cobra"
)

// buildLogTask builds a log task from the task defaults, overridden by explicitly set flags,
// and correlates it with the W3C TRACEPARENT environment variable when set.
func buildLogTask(cmd *cobra.Command) (*config.LogTask, error) {
	var options []config.LogTaskOption

	if cmd.Flags().Changed("body") {
		body, _ := cmd.Flags().GetString("body")
		options = append(options, config.WithLogBody(body))
	}
	if cmd.Flags().Changed("severity") {
		severity, _ := cmd.Flags().GetString("severity")
		options = append(options, config.WithLogSeverity(severity))
	}
	if cmd.Flags().Changed("severity-text") {
		severityText, _ := cmd.Flags().GetString("severity-text")
		options = append(options, config.WithLogSeverityText(severityText))
	}
	if cmd.Flags().Changed("attributes") {
		strAttrs, _ := cmd.Flags().GetStringToString("attributes")
		attrs := make(map[string]any, len(strAttrs))
		for k, v := range strAttrs {
			attrs[k] = v
		}
		options = append(options, config.WithLogAttributes(attrs))
	}
	if cmd.Flags().Changed("count") {
		count, _ := cmd.Flags().GetInt("count")
		options = append(options, config.WithLogCount(count))
	}
	if cmd.Flags().Changed("rate") {
		rate, _ := cmd.Flags().GetDuration("rate")
		options = append(options, config.WithLogRate(rate))
	}

	traceID, spanID, err := traces.ParentFromEnv()
	if err != nil {
		return nil, err
	}
	if traceID != "" {
		options = append(options, config.WithLogTraceID(traceID), config.WithLogSpanID(spanID))
	}

	lt := config.NewLogTask(options...)

	if err := lt.Validate(); err != nil {
		return nil, err
	}

	slog.Debug(
		"loaded config",
		"body", lt.Body,
		"severity", lt.Severity,
		"severity_text", lt.SeverityText,
		"count", lt.Count,
		"rate", lt.Rate,
		"trace_id", lt.TraceID,
		"span_id", lt.SpanID,
		"attributes", lt.Attributes,
	)
	return lt, nil
}
