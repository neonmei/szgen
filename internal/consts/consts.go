package consts

import (
	"math"
	"time"
)

const (
	AggregationExplicitBucketHistogram = "explicit_bucket_histogram"
	AggregationExponentialHistogram    = "base2_exponential_histogram"
	ExecutorStrategySerial             = "serial"
	ExecutorStrategyConcurrent         = "concurrent"
	GeneratorConstant                  = "constant"
	GeneratorRandom                    = "random"
	GeneratorSequence                  = "sequence"
	GeneratorSine                      = "sine"
	GeneratorStep                      = "step"
	LogSeverityDebug                   = "debug"
	LogSeverityError                   = "error"
	LogSeverityFatal                   = "fatal"
	LogSeverityInfo                    = "info"
	LogSeverityTrace                   = "trace"
	LogSeverityWarn                    = "warn"
	MetricTypeCounter                  = "counter"
	MetricTypeGauge                    = "gauge"
	MetricTypeHistogram                = "histogram"
	MetricTypeUpDownCounter            = "updowncounter"
	OutputJSON                         = "json"
	OutputQuiet                        = "quiet"
	OutputShell                        = "shell"
	OutputTraceparent                  = "traceparent"
	SpanKindClient                     = "client"
	SpanKindConsumer                   = "consumer"
	SpanKindInternal                   = "internal"
	SpanKindProducer                   = "producer"
	SpanKindServer                     = "server"
	SpanStatusError                    = "error"
	SpanStatusOk                       = "ok"
	SpanStatusUnset                    = "unset"
	TemporalityCumulative              = "cumulative"
	TemporalityDelta                   = "delta"
	ValueTypeFloat64                   = "float64"
	ValueTypeInt64                     = "int64"
)

const (
	InstrumentKindUndefined     = ""
	InstrumentKindCounter       = "counter"
	InstrumentKindGauge         = "gauge"
	InstrumentKindHistogram     = "histogram"
	InstrumentKindUpDownCounter = "updowncounter"
)

const (
	DefaultConfigFile        = "szgen.yaml"
	DefaultLogLevel          = "debug"
	DefaultCount             = 1
	DefaultDelta             = 1.0
	DefaultExecutorStrategy  = ExecutorStrategySerial
	DefaultExportTemporality = TemporalityDelta
	DefaultGenerator         = GeneratorConstant
	DefaultLoggerName        = "szgen"
	DefaultMeterName         = "szgen"
	DefaultTracerName        = "szgen"
	DefaultMetricKind        = MetricTypeCounter
	DefaultMetricName        = "szgen.metric"
	DefaultOTLPEndpoint      = "http://127.0.0.1:4317"
	DefaultOTLPInsecure      = true
	DefaultOTLPInterval      = time.Second
	DefaultOutputFormat      = OutputTraceparent
	DefaultRate              = time.Second
	DefaultLogBody           = "Hello world!"
	DefaultLogSeverity       = LogSeverityInfo
	DefaultSineGeneratorB    = 10
	DefaultSpanDuration      = time.Duration(0)
	DefaultSpanKind          = SpanKindInternal
	DefaultSpanName          = "szgen.span"
	DefaultSpanStatus        = SpanStatusUnset
	DefaultValue             = "1"
	DefaultValueType         = ValueTypeFloat64

	DefaultFlushTimeout    = 5 * time.Second
	DefaultFlushRetryDelay = 30 * time.Second

	DefaultOTelIntervalMillis = 1000
	DefaultOTelTimeoutMillis  = 1000
	DefaultOTelMaxSize        = 100
	DefaultOTelMaxScale       = 10

	DefaultFilePerm = 0o644

	ParamMaxConcurrency = "max_concurrency"

	// TraceparentEnv is the W3C trace context environment variable used to chain spans across commands.
	TraceparentEnv = "TRACEPARENT"

	SineParamIndexB      = 1
	SineParamIndexVShift = 2
	SineParamIndexHShift = 3
	SineFullCircle       = 2 * math.Pi

	// SignalExitCodeBase follows the shell convention: a process killed by signal N exits with 128+N.
	SignalExitCodeBase = 128
)
