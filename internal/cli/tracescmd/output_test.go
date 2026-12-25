package tracescmd

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

func testSpanContext(t *testing.T) trace.SpanContext {
	t.Helper()

	traceID, err := trace.TraceIDFromHex(testTraceID)
	require.NoError(t, err)
	spanID, err := trace.SpanIDFromHex(testSpanID)
	require.NoError(t, err)

	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	})
}

func TestValidateOutput(t *testing.T) {
	for _, format := range validOutputFormats {
		assert.NoError(t, validateOutput(format), format)
	}
	assert.ErrorContains(t, validateOutput("invalid"), "invalid output format")
}

func TestWriteOutput(t *testing.T) {
	sc := testSpanContext(t)
	wantTraceparent := "00-" + testTraceID + "-" + testSpanID + "-01"

	t.Run("traceparent", func(t *testing.T) {
		var out bytes.Buffer
		require.NoError(t, writeOutput(&out, sc, consts.OutputTraceparent))
		assert.Equal(t, wantTraceparent+"\n", out.String())
	})

	t.Run("json", func(t *testing.T) {
		var out bytes.Buffer
		require.NoError(t, writeOutput(&out, sc, consts.OutputJSON))

		var got map[string]string
		require.NoError(t, json.Unmarshal(out.Bytes(), &got))
		assert.Equal(t, map[string]string{
			"trace_id":    testTraceID,
			"span_id":     testSpanID,
			"traceparent": wantTraceparent,
		}, got)
	})

	t.Run("shell", func(t *testing.T) {
		var out bytes.Buffer
		require.NoError(t, writeOutput(&out, sc, consts.OutputShell))
		assert.Equal(t, "export TRACEPARENT="+wantTraceparent+"\n", out.String())
	})

	t.Run("quiet", func(t *testing.T) {
		var out bytes.Buffer
		require.NoError(t, writeOutput(&out, sc, consts.OutputQuiet))
		assert.Empty(t, out.String())
	})
}
