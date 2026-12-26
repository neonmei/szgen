package config

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/neonmei/szgen/internal/consts"
	"go.opentelemetry.io/otel/trace"
)

var (
	metricNameRegex = regexp.MustCompile(`^[a-zA-Z]{1}[\w\.]+$`)

	validMetricTypes   = []string{consts.MetricTypeCounter, consts.MetricTypeGauge, consts.MetricTypeHistogram, consts.MetricTypeUpDownCounter}
	validTemporalities = []string{consts.TemporalityCumulative, consts.TemporalityDelta}
	validGenerators    = []string{
		consts.GeneratorConstant,
		consts.GeneratorRandom,
		consts.GeneratorStep,
		consts.GeneratorSine,
		consts.GeneratorSequence,
	}
	validValueTypes      = []string{consts.ValueTypeInt64, consts.ValueTypeFloat64}
	validInstrumentKinds = []string{
		consts.InstrumentKindUndefined,
		consts.InstrumentKindCounter,
		consts.InstrumentKindGauge,
		consts.InstrumentKindHistogram,
		consts.InstrumentKindUpDownCounter,
	}
	validSpanKinds     = []string{consts.SpanKindInternal, consts.SpanKindServer, consts.SpanKindClient, consts.SpanKindProducer, consts.SpanKindConsumer}
	validSpanStatuses  = []string{consts.SpanStatusUnset, consts.SpanStatusOk, consts.SpanStatusError}
	validLogSeverities = []string{
		consts.LogSeverityTrace, consts.LogSeverityDebug, consts.LogSeverityInfo,
		consts.LogSeverityWarn, consts.LogSeverityError, consts.LogSeverityFatal,
	}
)

func ValidateMetricKind(metricKind string) error {
	if !slices.Contains(validMetricTypes, metricKind) {
		return fmt.Errorf("invalid type '%s', must be one of: %s", metricKind, strings.Join(validMetricTypes, ", "))
	}

	return nil
}

func ValidateInstrumentKind(instrumentKind string) error {
	if !slices.Contains(validInstrumentKinds, instrumentKind) {
		return fmt.Errorf("invalid instrument kind '%s', must be one of: %s", instrumentKind, strings.Join(validInstrumentKinds, ", "))
	}

	return nil
}

func ValidateGenerator(name string) error {
	if !slices.Contains(validGenerators, name) {
		return fmt.Errorf("invalid generator '%s', must be one of: %s", name, strings.Join(validGenerators, ", "))
	}

	return nil
}

func ValidateTemporality(temporality string) error {
	if !slices.Contains(validTemporalities, temporality) {
		return fmt.Errorf("export: invalid temporality '%s', must be one of: %s", temporality, strings.Join(validTemporalities, ", "))
	}

	return nil
}

func ValidateValueType(valueType string) error {
	if !slices.Contains(validValueTypes, valueType) {
		return fmt.Errorf("invalid value type '%s', must be one of: %s", valueType, strings.Join(validValueTypes, ", "))
	}

	return nil
}

func ValidateSpanKind(kind string) error {
	if !slices.Contains(validSpanKinds, kind) {
		return fmt.Errorf("invalid span kind '%s', must be one of: %s", kind, strings.Join(validSpanKinds, ", "))
	}

	return nil
}

func ValidateSpanStatus(status string) error {
	if !slices.Contains(validSpanStatuses, status) {
		return fmt.Errorf("invalid span status '%s', must be one of: %s", status, strings.Join(validSpanStatuses, ", "))
	}

	return nil
}

func ValidateLogSeverity(severity string) error {
	if !slices.Contains(validLogSeverities, severity) {
		return fmt.Errorf("invalid log severity '%s', must be one of: %s", severity, strings.Join(validLogSeverities, ", "))
	}

	return nil
}

// ValidateTraceID accepts an empty value or a valid 32-character hexadecimal trace id.
func ValidateTraceID(traceID string) error {
	if traceID == "" {
		return nil
	}

	if _, err := trace.TraceIDFromHex(traceID); err != nil {
		return fmt.Errorf("invalid trace id %q: %w", traceID, err)
	}

	return nil
}

// ValidateSpanID accepts an empty value or a valid 16-character hexadecimal span id.
func ValidateSpanID(spanID string) error {
	if spanID == "" {
		return nil
	}

	if _, err := trace.SpanIDFromHex(spanID); err != nil {
		return fmt.Errorf("invalid span id %q: %w", spanID, err)
	}

	return nil
}

// ValidateMetricName validates with OpenTelemetry naming conventions.
// This means name must start with a letter, and can contain letters, numbers, underscores, and dots.
//
// REF: https://opentelemetry.io/docs/specs/semconv/general/naming/
func ValidateMetricName(metricName string) error {
	if l := len(metricName); l == 0 || l > 255 {
		return fmt.Errorf("invalid metric length %d, should be between 1-255 characters", l)
	}

	if !metricNameRegex.MatchString(metricName) {
		return fmt.Errorf("invalid metric name %s, please see OTel guidelines", metricName)
	}
	return nil
}
