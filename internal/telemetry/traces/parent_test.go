package traces

import (
	"testing"

	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParentFromEnv(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "")

		traceID, parentSpanID, err := ParentFromEnv()
		require.NoError(t, err)
		assert.Empty(t, traceID)
		assert.Empty(t, parentSpanID)
	})

	t.Run("valid", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

		traceID, parentSpanID, err := ParentFromEnv()
		require.NoError(t, err)
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", traceID)
		assert.Equal(t, "00f067aa0ba902b7", parentSpanID)
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "garbage")

		_, _, err := ParentFromEnv()
		assert.ErrorContains(t, err, "invalid TRACEPARENT")
	})
}

func TestSpanContextFromEnv(t *testing.T) {
	t.Run("unset returns invalid span context", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "")

		sc, err := SpanContextFromEnv()
		require.NoError(t, err)
		assert.False(t, sc.IsValid())
	})

	t.Run("sampled traceparent preserves sampled flag", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

		sc, err := SpanContextFromEnv()
		require.NoError(t, err)
		assert.True(t, sc.IsValid())
		assert.True(t, sc.IsSampled())
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", sc.TraceID().String())
		assert.Equal(t, "00f067aa0ba902b7", sc.SpanID().String())
	})

	t.Run("unsampled traceparent preserves unsampled flag", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00")

		sc, err := SpanContextFromEnv()
		require.NoError(t, err)
		assert.True(t, sc.IsValid())
		assert.False(t, sc.IsSampled())
	})

	t.Run("invalid traceparent returns exact error", func(t *testing.T) {
		t.Setenv(consts.TraceparentEnv, "garbage")

		_, err := SpanContextFromEnv()
		assert.EqualError(t, err, `invalid TRACEPARENT "garbage": expected a W3C traceparent like 00-<32 hex>-<16 hex>-<2 hex>`)
	})
}

func TestRemoteParent(t *testing.T) {
	t.Run("no ids", func(t *testing.T) {
		sc, err := remoteParent("", "")
		require.NoError(t, err)
		assert.False(t, sc.IsValid())
	})

	t.Run("both ids", func(t *testing.T) {
		sc, err := remoteParent("4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7")
		require.NoError(t, err)
		assert.True(t, sc.IsValid())
		assert.True(t, sc.IsRemote())
		assert.True(t, sc.IsSampled())
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", sc.TraceID().String())
		assert.Equal(t, "00f067aa0ba902b7", sc.SpanID().String())
	})

	t.Run("trace id only synthesizes a parent reference", func(t *testing.T) {
		sc, err := remoteParent("4bf92f3577b34da6a3ce929d0e0e4736", "")
		require.NoError(t, err)
		assert.True(t, sc.IsValid())
		assert.True(t, sc.SpanID().IsValid())
	})

	t.Run("invalid ids", func(t *testing.T) {
		_, err := remoteParent("not-hex", "")
		assert.ErrorContains(t, err, "invalid trace id")

		_, err = remoteParent("4bf92f3577b34da6a3ce929d0e0e4736", "not-hex")
		assert.ErrorContains(t, err, "invalid parent span id")
	})
}
