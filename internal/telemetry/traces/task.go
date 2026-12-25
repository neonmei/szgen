package traces

import (
	"context"
	"log/slog"
	"time"

	"github.com/neonmei/szgen/internal/config"
	"github.com/neonmei/szgen/internal/runner"
	"go.opentelemetry.io/otel/trace"
)

// traceTask emits a configured trace repeatedly: each iteration emits the root span and its
// children with fresh ids and synthetic timestamps, spaced by the task rate.
type traceTask struct {
	cfg config.SpanTask
}

// NewTask creates a runnable task from model (file, cli, etc) configuration.
func NewTask(cfg config.SpanTask) (runner.Task, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &traceTask{cfg: cfg}, nil
}

func (t *traceTask) Name() string {
	return t.cfg.Name
}

func (t *traceTask) Execute(ctx context.Context) error {
	slog.Info("Trace task running", "trace", t.cfg.Name, "count", t.cfg.Count, "interval", t.cfg.Rate)

	// The external parent is resolved once: every iteration joins the same trace when ids are set.
	parent, err := remoteParent(t.cfg.TraceID, t.cfg.ParentSpanID)
	if err != nil {
		return err
	}
	if parent.IsValid() {
		ctx = trace.ContextWithRemoteSpanContext(ctx, parent)
	}

	ticker := time.NewTicker(t.cfg.Rate)
	defer ticker.Stop()

	for i := 0; i < t.cfg.Count; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			emitSpan(ctx, t.cfg, time.Now())
		}
	}

	slog.Info("Completed execution", "trace", t.cfg.Name)
	return nil
}
