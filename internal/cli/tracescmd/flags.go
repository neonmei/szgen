package tracescmd

import (
	"fmt"
	"log/slog"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/telemetry/traces"
	"github.com/spf13/cobra"
	"go.opentelemetry.io/otel/trace"
)

// buildSpanTask builds a span task from the task defaults, overridden by explicitly set flags
// and the TRACEPARENT environment variable.
func buildSpanTask(cmd *cobra.Command) (*config.SpanTask, error) {
	var options []config.SpanTaskOption

	if cmd.Flags().Changed("name") {
		name, _ := cmd.Flags().GetString("name")
		options = append(options, config.WithSpanName(name))
	}
	if cmd.Flags().Changed("duration") {
		duration, _ := cmd.Flags().GetDuration("duration")
		options = append(options, config.WithSpanDuration(duration))
	}
	if cmd.Flags().Changed("count") {
		count, _ := cmd.Flags().GetInt("count")
		options = append(options, config.WithSpanCount(count))
	}
	if cmd.Flags().Changed("rate") {
		rate, _ := cmd.Flags().GetDuration("rate")
		options = append(options, config.WithSpanRate(rate))
	}
	if cmd.Flags().Changed("kind") {
		kind, _ := cmd.Flags().GetString("kind")
		options = append(options, config.WithSpanKind(kind))
	}
	if cmd.Flags().Changed("status") {
		status, _ := cmd.Flags().GetString("status")
		options = append(options, config.WithSpanStatus(status))
	}
	if cmd.Flags().Changed("status-description") {
		description, _ := cmd.Flags().GetString("status-description")
		options = append(options, config.WithSpanStatusDescription(description))
	}
	if cmd.Flags().Changed("attributes") {
		strAttrs, _ := cmd.Flags().GetStringToString("attributes")
		attrs := make(map[string]any, len(strAttrs))
		for k, v := range strAttrs {
			attrs[k] = v
		}
		options = append(options, config.WithSpanAttributes(attrs))
	}

	traceID, parentSpanID, err := resolveParent(cmd)
	if err != nil {
		return nil, err
	}
	if traceID != "" {
		options = append(options, config.WithTraceID(traceID))
	}
	if parentSpanID != "" {
		options = append(options, config.WithParentSpanID(parentSpanID))
	}

	st := config.NewSpanTask(options...)

	if err := st.Validate(); err != nil {
		return nil, err
	}

	slog.Debug(
		"loaded config",
		"span", st.Name,
		"kind", st.Kind,
		"duration", st.Duration,
		"count", st.Count,
		"rate", st.Rate,
		"status", st.Status,
		"trace_id", st.TraceID,
		"parent_span_id", st.ParentSpanID,
		"attributes", st.Attributes,
	)
	return st, nil
}

// resolveParent resolves the parent trace and span ids: explicit flags override TRACEPARENT.
// A parent inherited from a different trace than --trace-id is dropped, unless --parent-span-id sets it.
func resolveParent(cmd *cobra.Command) (string, string, error) {
	traceID, parentSpanID, err := traces.ParentFromEnv()
	if err != nil {
		return "", "", err
	}

	if cmd.Flags().Changed("trace-id") {
		raw, _ := cmd.Flags().GetString("trace-id")
		parsed, err := trace.TraceIDFromHex(raw)
		if err != nil {
			return "", "", fmt.Errorf("invalid --trace-id %q: %w", raw, err)
		}
		if parsed.String() != traceID {
			parentSpanID = ""
		}
		traceID = parsed.String()
	}

	if cmd.Flags().Changed("parent-span-id") {
		raw, _ := cmd.Flags().GetString("parent-span-id")
		parsed, err := trace.SpanIDFromHex(raw)
		if err != nil {
			return "", "", fmt.Errorf("invalid --parent-span-id %q: %w", raw, err)
		}
		parentSpanID = parsed.String()
	}

	return traceID, parentSpanID, nil
}
