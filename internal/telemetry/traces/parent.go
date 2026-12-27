package traces

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"

	"github.com/neonmei/szgen/internal/consts"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// SpanContextFromEnv reads the W3C span context from the TRACEPARENT environment variable,
// preserving its trace flags. It returns an invalid SpanContext when the variable is unset,
// and an error when it is malformed.
func SpanContextFromEnv() (trace.SpanContext, error) {
	env := os.Getenv(consts.TraceparentEnv)
	if env == "" {
		return trace.SpanContext{}, nil
	}

	ctx := propagation.TraceContext{}.Extract(context.Background(), propagation.MapCarrier{"traceparent": env})
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return trace.SpanContext{}, fmt.Errorf("invalid %s %q: expected a W3C traceparent like 00-<32 hex>-<16 hex>-<2 hex>", consts.TraceparentEnv, env)
	}

	return sc, nil
}

// ParentFromEnv reads the parent trace and span ids from the W3C TRACEPARENT environment variable.
// It returns empty ids when the variable is unset, and an error when it is malformed.
func ParentFromEnv() (string, string, error) {
	sc, err := SpanContextFromEnv()
	if err != nil || !sc.IsValid() {
		return "", "", err
	}

	return sc.TraceID().String(), sc.SpanID().String(), nil
}

// remoteParent builds the remote parent to emit under, sampled so the default sampler exports it.
// A trace id without a parent span id gets a synthesized parent reference: the OTel API cannot
// attach a parentless span to a chosen trace, so the span points at a span id no backend knows.
func remoteParent(traceID, parentSpanID string) (trace.SpanContext, error) {
	if traceID == "" {
		return trace.SpanContext{}, nil
	}

	tid, err := trace.TraceIDFromHex(traceID)
	if err != nil {
		return trace.SpanContext{}, fmt.Errorf("invalid trace id %q: %w", traceID, err)
	}

	var sid trace.SpanID
	if parentSpanID != "" {
		sid, err = trace.SpanIDFromHex(parentSpanID)
		if err != nil {
			return trace.SpanContext{}, fmt.Errorf("invalid parent span id %q: %w", parentSpanID, err)
		}
	} else if _, err := rand.Read(sid[:]); err != nil {
		return trace.SpanContext{}, fmt.Errorf("failed to generate parent span id: %w", err)
	}

	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	}), nil
}
