package config

import (
	"fmt"
	"time"

	"github.com/neonmei/szgen/internal/consts"
)

type (
	LogTaskOption func(*LogTask)
	LogTask       struct {
		Body         string         `yaml:"body"`
		Severity     string         `yaml:"severity,omitempty"`
		SeverityText string         `yaml:"severity_text,omitempty"`
		Attributes   map[string]any `yaml:"attributes,omitempty"`
		TraceID      string         `yaml:"trace_id,omitempty"`
		SpanID       string         `yaml:"span_id,omitempty"`
		Count        int            `yaml:"count,omitempty"`
		Rate         time.Duration  `yaml:"rate,omitempty"`
	}
)

func NewLogTask(options ...LogTaskOption) *LogTask {
	lt := &LogTask{
		Body:     consts.DefaultLogBody,
		Severity: consts.DefaultLogSeverity,
		Count:    consts.DefaultCount,
		Rate:     consts.DefaultRate,
	}

	for _, option := range options {
		option(lt)
	}

	return lt
}

func (lt *LogTask) Validate() error {
	if err := ValidateLogSeverity(lt.Severity); err != nil {
		return err
	}

	if lt.Count <= 0 {
		return fmt.Errorf("log task: count must be positive, got %d", lt.Count)
	}

	if lt.Rate <= 0 {
		return fmt.Errorf("log task: rate must be positive, got %s", lt.Rate)
	}

	if err := ValidateTraceID(lt.TraceID); err != nil {
		return err
	}

	if err := ValidateSpanID(lt.SpanID); err != nil {
		return err
	}

	if lt.SpanID != "" && lt.TraceID == "" {
		return fmt.Errorf("log task: span id requires a trace id")
	}

	return nil
}

// UnmarshalYAML decodes over the task defaults, so omitted keys keep their default values.
func (lt *LogTask) UnmarshalYAML(unmarshal func(any) error) error {
	defaultTask := NewLogTask()

	type rawLogTask LogTask
	if err := unmarshal((*rawLogTask)(defaultTask)); err != nil {
		return err
	}

	*lt = *defaultTask

	return nil
}

func WithLogBody(body string) LogTaskOption {
	return func(lt *LogTask) {
		lt.Body = body
	}
}

func WithLogSeverity(severity string) LogTaskOption {
	return func(lt *LogTask) {
		lt.Severity = severity
	}
}

func WithLogSeverityText(text string) LogTaskOption {
	return func(lt *LogTask) {
		lt.SeverityText = text
	}
}

func WithLogAttributes(attrs map[string]any) LogTaskOption {
	return func(lt *LogTask) {
		lt.Attributes = attrs
	}
}

func WithLogTraceID(traceID string) LogTaskOption {
	return func(lt *LogTask) {
		lt.TraceID = traceID
	}
}

func WithLogSpanID(spanID string) LogTaskOption {
	return func(lt *LogTask) {
		lt.SpanID = spanID
	}
}

func WithLogCount(count int) LogTaskOption {
	return func(lt *LogTask) {
		lt.Count = count
	}
}

func WithLogRate(rate time.Duration) LogTaskOption {
	return func(lt *LogTask) {
		lt.Rate = rate
	}
}
