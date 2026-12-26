package tracescmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/neonmei/szgen/internal/consts"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

var validOutputFormats = []string{consts.OutputTraceparent, consts.OutputJSON, consts.OutputShell, consts.OutputQuiet}

func validateOutput(format string) error {
	if !slices.Contains(validOutputFormats, format) {
		return fmt.Errorf("invalid output format '%s', must be one of: %s", format, strings.Join(validOutputFormats, ", "))
	}

	return nil
}

// writeOutput prints the emitted span's context to w in the requested format.
func writeOutput(w io.Writer, sc trace.SpanContext, format string) error {
	if format == consts.OutputQuiet {
		return nil
	}

	tp := traceparent(sc)

	switch format {
	case consts.OutputJSON:
		return json.NewEncoder(w).Encode(map[string]string{
			"trace_id":    sc.TraceID().String(),
			"span_id":     sc.SpanID().String(),
			"traceparent": tp,
		})
	case consts.OutputShell:
		_, err := fmt.Fprintf(w, "export %s=%s\n", consts.TraceparentEnv, tp)
		return err
	default:
		_, err := fmt.Fprintln(w, tp)
		return err
	}
}

// traceparent renders the span context as a W3C traceparent header value.
func traceparent(sc trace.SpanContext) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(trace.ContextWithSpanContext(context.Background(), sc), carrier)
	return carrier["traceparent"]
}
