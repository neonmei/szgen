package app

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/neonmei/szgen/internal/runner"
	"github.com/neonmei/szgen/internal/runner/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	logsproto "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	commonproto "go.opentelemetry.io/proto/otlp/common/v1"
	logrecordproto "go.opentelemetry.io/proto/otlp/logs/v1"
	"google.golang.org/protobuf/proto"
)

// withGlobalOtelConfig points the global otelconf file at content, so tests do not depend on the user's file.
func withGlobalOtelConfig(t *testing.T, content string) {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "szgen"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "szgen", "opentelemetry.yaml"), []byte(content), 0o644))
}

func ptr[T any](v T) *T {
	return &v
}

func TestExecutorOverrides(t *testing.T) {
	fileConfig := func() config.ExecutorConfig {
		return config.NewExecutorConfig(
			config.WithExecutorStrategy(consts.ExecutorStrategyConcurrent),
			config.WithExecutorParams(map[string]any{consts.ParamMaxConcurrency: 4}),
		)
	}

	t.Run("no overrides keep config", func(t *testing.T) {
		ec := fileConfig()
		ExecutorOverrides{}.apply(&ec)

		assert.Equal(t, fileConfig(), ec)
	})

	t.Run("overrides replace config", func(t *testing.T) {
		ec := fileConfig()
		ExecutorOverrides{Strategy: ptr(consts.ExecutorStrategySerial), MaxConcurrency: ptr(0)}.apply(&ec)

		assert.Equal(t, consts.ExecutorStrategySerial, ec.Strategy)
		assert.Equal(t, 0, ec.Params[consts.ParamMaxConcurrency])
	})

	t.Run("nil params", func(t *testing.T) {
		ec := config.ExecutorConfig{Strategy: consts.ExecutorStrategySerial}
		ExecutorOverrides{MaxConcurrency: ptr(2)}.apply(&ec)

		assert.Equal(t, 2, ec.Params[consts.ParamMaxConcurrency])
	})
}

func TestLoad(t *testing.T) {
	withGlobalOtelConfig(t, "log_level: debug\n")

	cfg, err := Load(
		Options{Version: "1.2.3", Executor: ExecutorOverrides{Strategy: ptr(consts.ExecutorStrategyConcurrent)}},
		config.WithMetricTasks(*config.NewMetricTask()),
	)
	require.NoError(t, err)

	assert.Equal(t, "debug", cfg.OpenTelemetry["log_level"], "global otelconf file is merged")
	assert.Contains(t, cfg.OpenTelemetry["resource"].(map[string]any)["attributes"],
		map[string]any{"name": "service.version", "value": "1.2.3", "type": "string"})
	assert.Equal(t, consts.ExecutorStrategyConcurrent, cfg.Executor.Strategy)
	assert.Len(t, cfg.Metrics.Tasks, 1)

	t.Run("layer error", func(t *testing.T) {
		_, err := Load(Options{}, config.WithSzgenConfigFile("/nonexist.yaml"))
		assert.ErrorContains(t, err, "failed to load config: failed to read szgen config file /nonexist.yaml")
	})
}

func TestExecute(t *testing.T) {
	withGlobalOtelConfig(t, "disabled: true\n")

	t.Run("invalid configuration", func(t *testing.T) {
		cfg, err := Load(Options{})
		require.NoError(t, err)

		assert.EqualError(t, Execute(cfg), "invalid configuration: no tasks defined in configuration")
	})

	t.Run("runs configured tasks", func(t *testing.T) {
		task := config.NewMetricTask(config.WithRate(1), config.WithCount(2))
		cfg, err := Load(Options{}, config.WithMetricTasks(*task))
		require.NoError(t, err)

		assert.NoError(t, Execute(cfg))
	})

	t.Run("runs configured trace tasks", func(t *testing.T) {
		task := config.NewSpanTask(
			config.WithSpanRate(time.Millisecond),
			config.WithSpanCount(2),
			config.WithChildren(*config.NewSpanTask(config.WithSpanName("child"))),
		)
		cfg, err := Load(Options{}, config.WithSpanTasks(*task))
		require.NoError(t, err)

		assert.NoError(t, Execute(cfg))
	})

	t.Run("task creation error", func(t *testing.T) {
		task := config.NewMetricTask(config.WithType(consts.ValueTypeInt64), config.WithValue("1.5"))
		cfg, err := Load(Options{}, config.WithMetricTasks(*task))
		require.NoError(t, err)

		assert.EqualError(t, Execute(cfg), "failed to create task 1: create counter iterator: invalid int64 value: 1.5")
	})
}

func TestExecute_LogsFromConfig(t *testing.T) {
	var mu sync.Mutex
	var received []*logrecordproto.LogRecord

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/logs" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var req logsproto.ExportLogsServiceRequest
		require.NoError(t, proto.Unmarshal(body, &req))
		mu.Lock()
		for _, rs := range req.ResourceLogs {
			for _, ss := range rs.ScopeLogs {
				received = append(received, ss.LogRecords...)
			}
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write([]byte{})
	}))
	defer srv.Close()

	// TRACEPARENT is set to unrelated ids to prove run only correlates via explicit YAML fields.
	t.Setenv("TRACEPARENT", "00-11111111111111111111111111111111-2222222222222222-01")
	withGlobalOtelConfig(t, "log_level: info\n")

	configPath := filepath.Join(t.TempDir(), "logs.yaml")
	require.NoError(t, os.WriteFile(configPath, fmt.Appendf(nil, `
opentelemetry:
  logger_provider:
    processors:
      - simple:
          exporter:
            otlp_http:
              endpoint: %q
              insecure: true
  meter_provider:
    readers: []
logs:
  tasks:
    - body: correlated message
      severity: error
      trace_id: "4bf92f3577b34da6a3ce929d0e0e4736"
      span_id: "00f067aa0ba902b7"
      count: 2
      rate: 1ms
      attributes:
        status: 500
        fatal: true
    - body: standalone message
`, srv.URL), 0o644))

	cfg, err := Load(Options{Version: "test"}, config.WithSzgenConfigFile(configPath))
	require.NoError(t, err)
	require.NoError(t, Execute(cfg))

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, received, 3)

	first := received[0]
	assert.Equal(t, "correlated message", first.Body.GetStringValue())
	assert.EqualValues(t, 17, first.SeverityNumber, "ERROR severity number")
	assert.Equal(t, "ERROR", first.SeverityText)
	assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", hex.EncodeToString(first.TraceId))
	assert.Equal(t, "00f067aa0ba902b7", hex.EncodeToString(first.SpanId))
	assert.Positive(t, first.TimeUnixNano)

	attrs := map[string]any{}
	for _, kv := range first.Attributes {
		switch v := kv.Value.Value.(type) {
		case *commonproto.AnyValue_IntValue:
			attrs[kv.Key] = v.IntValue
		case *commonproto.AnyValue_BoolValue:
			attrs[kv.Key] = v.BoolValue
		case *commonproto.AnyValue_StringValue:
			attrs[kv.Key] = v.StringValue
		}
	}
	assert.Equal(t, map[string]any{"status": int64(500), "fatal": true}, attrs, "YAML attribute types are preserved")

	assert.Equal(t, received[0].TraceId, received[1].TraceId)
	assert.Equal(t, received[0].SpanId, received[1].SpanId)

	last := received[2]
	assert.Equal(t, "standalone message", last.Body.GetStringValue())
	assert.Equal(t, "INFO", last.SeverityText)
	assert.Empty(t, last.TraceId, "standalone config log has zero trace id; run must ignore TRACEPARENT")
	assert.Empty(t, last.SpanId)
}

func TestExecuteTasks(t *testing.T) {
	withGlobalOtelConfig(t, "disabled: true\n")

	t.Run("runs given tasks without config tasks", func(t *testing.T) {
		cfg, err := Load(Options{})
		require.NoError(t, err)

		task := &mocks.MockTask{NameVal: "mock"}
		require.NoError(t, ExecuteTasks(cfg, task))
		assert.Equal(t, 1, task.ExecuteCalled)
	})

	t.Run("task error is returned", func(t *testing.T) {
		cfg, err := Load(Options{})
		require.NoError(t, err)

		err = ExecuteTasks(cfg, &mocks.MockTask{NameVal: "mock", ExecuteErr: assert.AnError})
		assert.ErrorIs(t, err, assert.AnError)
	})

	t.Run("invalid opentelemetry configuration", func(t *testing.T) {
		cfg, err := Load(Options{})
		require.NoError(t, err)
		cfg.OpenTelemetry = nil

		assert.EqualError(t, ExecuteTasks(cfg), "invalid configuration: no opentelemetry configuration found")
	})
}

func TestSignalContextCancel(t *testing.T) {
	ctx, cancel := signalContext(context.Background())
	cancel()

	assert.ErrorIs(t, ctx.Err(), context.Canceled)
	_, bySignal := runner.SignalCause(ctx)
	assert.False(t, bySignal)
}
