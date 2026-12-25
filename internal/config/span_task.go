package config

import (
	"fmt"
	"time"

	"github.com/neonmei/szgen/internal/consts"
	"gopkg.in/yaml.v3"
)

type (
	SpanTaskOption func(*SpanTask)
	SpanTask       struct {
		Name              string         `yaml:"name"`
		Duration          time.Duration  `yaml:"duration,omitempty"`
		Attributes        map[string]any `yaml:"attributes,omitempty"`
		TraceID           string         `yaml:"trace_id,omitempty"`
		ParentSpanID      string         `yaml:"parent_span_id,omitempty"`
		Kind              string         `yaml:"kind,omitempty"`
		Status            string         `yaml:"status,omitempty"`
		StatusDescription string         `yaml:"status_description,omitempty"`
	}
)

func NewSpanTask(options ...SpanTaskOption) *SpanTask {
	st := &SpanTask{
		Name:     consts.DefaultSpanName,
		Duration: consts.DefaultSpanDuration,
		Kind:     consts.DefaultSpanKind,
		Status:   consts.DefaultSpanStatus,
	}

	for _, option := range options {
		option(st)
	}

	return st
}

func (st *SpanTask) Validate() error {
	if st.Name == "" {
		return fmt.Errorf("span name cannot be empty")
	}

	if err := ValidateSpanKind(st.Kind); err != nil {
		return fmt.Errorf("span %q: %w", st.Name, err)
	}

	if err := ValidateSpanStatus(st.Status); err != nil {
		return fmt.Errorf("span %q: %w", st.Name, err)
	}

	if st.StatusDescription != "" && st.Status != consts.SpanStatusError {
		return fmt.Errorf("span %q: status description requires status %q", st.Name, consts.SpanStatusError)
	}

	if st.Duration < 0 {
		return fmt.Errorf("span %q: duration cannot be negative, got %s", st.Name, st.Duration)
	}

	if err := ValidateTraceID(st.TraceID); err != nil {
		return fmt.Errorf("span %q: %w", st.Name, err)
	}

	if err := ValidateSpanID(st.ParentSpanID); err != nil {
		return fmt.Errorf("span %q: %w", st.Name, err)
	}

	if st.ParentSpanID != "" && st.TraceID == "" {
		return fmt.Errorf("span %q: parent span id requires a trace id", st.Name)
	}

	return nil
}

func (st *SpanTask) UnmarshalYAML(node *yaml.Node) error {
	defaultTask := NewSpanTask()

	type rawSpanTask SpanTask
	if err := node.Decode((*rawSpanTask)(defaultTask)); err != nil {
		return err
	}

	*st = *defaultTask

	return nil
}

func WithSpanName(name string) SpanTaskOption {
	return func(st *SpanTask) {
		st.Name = name
	}
}

func WithSpanDuration(duration time.Duration) SpanTaskOption {
	return func(st *SpanTask) {
		st.Duration = duration
	}
}

func WithSpanAttributes(attrs map[string]any) SpanTaskOption {
	return func(st *SpanTask) {
		st.Attributes = attrs
	}
}

func WithTraceID(traceID string) SpanTaskOption {
	return func(st *SpanTask) {
		st.TraceID = traceID
	}
}

func WithParentSpanID(spanID string) SpanTaskOption {
	return func(st *SpanTask) {
		st.ParentSpanID = spanID
	}
}

func WithSpanKind(kind string) SpanTaskOption {
	return func(st *SpanTask) {
		st.Kind = kind
	}
}

func WithSpanStatus(status string) SpanTaskOption {
	return func(st *SpanTask) {
		st.Status = status
	}
}

func WithSpanStatusDescription(description string) SpanTaskOption {
	return func(st *SpanTask) {
		st.StatusDescription = description
	}
}
