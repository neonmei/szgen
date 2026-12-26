// Package logs emits synthetic OpenTelemetry log records from a LogTask.
package logs

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/consts"
	"github.com/neonmei/szgen/internal/telemetry"
	otel_log "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/trace"
)

var severities = map[string]otel_log.Severity{
	consts.LogSeverityTrace: otel_log.SeverityTrace,
	consts.LogSeverityDebug: otel_log.SeverityDebug,
	consts.LogSeverityInfo:  otel_log.SeverityInfo,
	consts.LogSeverityWarn:  otel_log.SeverityWarn,
	consts.LogSeverityError: otel_log.SeverityError,
	consts.LogSeverityFatal: otel_log.SeverityFatal,
}

// LogTask emits a log record repeated Count times spaced by Rate. The first record is
// emitted immediately, and when TraceID is set every record carries that trace context.
type LogTask struct {
	cfg   config.LogTask
	attrs []otel_log.KeyValue
}

func NewLogTask(cfg config.LogTask) (*LogTask, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	attrs := telemetry.ParseAttributes(cfg.Attributes)
	logAttrs := make([]otel_log.KeyValue, len(attrs))
	for i, kv := range attrs {
		logAttrs[i] = otel_log.KeyValueFromAttribute(kv)
	}

	return &LogTask{cfg: cfg, attrs: logAttrs}, nil
}

func (t *LogTask) Name() string {
	return t.cfg.Body
}

func (t *LogTask) Execute(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if t.cfg.TraceID != "" {
		traceCtx, err := correlationContext(ctx, t.cfg.TraceID, t.cfg.SpanID)
		if err != nil {
			return err
		}
		ctx = traceCtx
	}

	if t.cfg.Count > 1 {
		slog.Info("Emitting logs", "body", t.cfg.Body, "count", t.cfg.Count, "interval", t.cfg.Rate)
	}

	logger := global.Logger(consts.DefaultLoggerName)
	t.emit(ctx, logger)
	if t.cfg.Count == 1 {
		return ctx.Err()
	}

	ticker := time.NewTicker(t.cfg.Rate)
	defer ticker.Stop()

	for i := 1; i < t.cfg.Count; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			t.emit(ctx, logger)
		}
	}

	return ctx.Err()
}

func (t *LogTask) emit(ctx context.Context, logger otel_log.Logger) {
	now := time.Now()
	rec := &otel_log.Record{}
	rec.SetTimestamp(now)
	rec.SetBody(otel_log.StringValue(t.cfg.Body))
	rec.SetSeverity(severities[t.cfg.Severity])

	severityText := t.cfg.SeverityText
	if severityText == "" {
		severityText = strings.ToUpper(t.cfg.Severity)
	}
	rec.SetSeverityText(severityText)
	rec.AddAttributes(t.attrs...)

	flusher.emit(ctx, logger, *rec)
	slog.Debug("Emitted log", "severity", t.cfg.Severity)
}

// correlationContext puts the trace and span ids into ctx so the SDK logger attaches them
// to every record emitted with it.
func correlationContext(ctx context.Context, traceID, spanID string) (context.Context, error) {
	tid, err := trace.TraceIDFromHex(traceID)
	if err != nil {
		return nil, fmt.Errorf("invalid trace id %q: %w", traceID, err)
	}

	var sid trace.SpanID
	if spanID != "" {
		sid, err = trace.SpanIDFromHex(spanID)
		if err != nil {
			return nil, fmt.Errorf("invalid span id %q: %w", spanID, err)
		}
	}

	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
	})
	return trace.ContextWithSpanContext(ctx, sc), nil
}
