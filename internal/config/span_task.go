package config

import (
	"fmt"
	"time"

	"github.com/neonmei/szgen/internal/consts"
)

type (
	SpanTaskOption func(*SpanTask)
	SpanTask       struct {
		Name              string         `yaml:"name"`
		Duration          time.Duration  `yaml:"duration,omitempty"`
		StartOffset       time.Duration  `yaml:"start_offset,omitempty"`
		Attributes        map[string]any `yaml:"attributes,omitempty"`
		TraceID           string         `yaml:"trace_id,omitempty"`
		ParentSpanID      string         `yaml:"parent_span_id,omitempty"`
		Kind              string         `yaml:"kind,omitempty"`
		Status            string         `yaml:"status,omitempty"`
		StatusDescription string         `yaml:"status_description,omitempty"`
		Count             int            `yaml:"count,omitempty"`
		Rate              time.Duration  `yaml:"rate,omitempty"`
		Children          []SpanTask     `yaml:"children,omitempty"`
	}
)

func NewSpanTask(options ...SpanTaskOption) *SpanTask {
	st := &SpanTask{
		Name:     consts.DefaultSpanName,
		Duration: consts.DefaultSpanDuration,
		Kind:     consts.DefaultSpanKind,
		Status:   consts.DefaultSpanStatus,
		Count:    consts.DefaultCount,
		Rate:     consts.DefaultRate,
	}

	for _, option := range options {
		option(st)
	}

	return st
}

// Validate checks the root span of a trace task, its repetition settings and its children.
func (st *SpanTask) Validate() error {
	if err := st.validateSpan(); err != nil {
		return err
	}

	if st.Count <= 0 {
		return fmt.Errorf("span %q: count must be positive, got %d", st.Name, st.Count)
	}

	if st.Rate <= 0 {
		return fmt.Errorf("span %q: rate must be positive, got %s", st.Name, st.Rate)
	}

	for i := range st.Children {
		if err := st.Children[i].validateChild(); err != nil {
			return fmt.Errorf("span %q: child[%d]: %w", st.Name, i, err)
		}
	}

	return nil
}

// validateSpan checks the fields every span shares, root or child.
func (st *SpanTask) validateSpan() error {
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

	if st.StartOffset < 0 {
		return fmt.Errorf("span %q: start offset cannot be negative, got %s", st.Name, st.StartOffset)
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

// validateChild checks a nested span: its parent comes from the nesting, so external ids are rejected.
// Count and rate only apply to the root task, they are ignored on children.
func (st *SpanTask) validateChild() error {
	if st.TraceID != "" || st.ParentSpanID != "" {
		return fmt.Errorf("span %q: children cannot set trace_id or parent_span_id", st.Name)
	}

	if err := st.validateSpan(); err != nil {
		return err
	}

	for i := range st.Children {
		if err := st.Children[i].validateChild(); err != nil {
			return fmt.Errorf("span %q: child[%d]: %w", st.Name, i, err)
		}
	}

	return nil
}

// UnmarshalYAML decodes over the task defaults, except for the name, which configuration files must set.
// It takes a func instead of a *yaml.Node because Node.Decode loses the strict mode of the decoder.
func (st *SpanTask) UnmarshalYAML(unmarshal func(any) error) error {
	defaultTask := NewSpanTask(WithSpanName(""))

	type rawSpanTask SpanTask
	if err := unmarshal((*rawSpanTask)(defaultTask)); err != nil {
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

func WithSpanStartOffset(offset time.Duration) SpanTaskOption {
	return func(st *SpanTask) {
		st.StartOffset = offset
	}
}

func WithSpanCount(count int) SpanTaskOption {
	return func(st *SpanTask) {
		st.Count = count
	}
}

func WithSpanRate(rate time.Duration) SpanTaskOption {
	return func(st *SpanTask) {
		st.Rate = rate
	}
}

func WithChildren(children ...SpanTask) SpanTaskOption {
	return func(st *SpanTask) {
		st.Children = children
	}
}
