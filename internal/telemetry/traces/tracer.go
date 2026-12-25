package traces

import (
	"github.com/neonmei/szgen/internal/consts"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

// tracer is resolved when a task runs, so the global provider is the one installed by the SDK.
func tracer() trace.Tracer {
	return otel.Tracer(consts.DefaultTracerName)
}
