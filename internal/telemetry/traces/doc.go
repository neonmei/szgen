// Package traces builds tasks that emit traces.
//
// The span task emits synthetic spans with configurable attributes, duration, parent trace/span
// ids and repetition, so multiple invocations can be chained into one trace.
//
// The exec task (Linux only) runs a command and records its process tree as an OpenTelemetry trace,
// with one span per process from fork (or start) to exit. When TRACEPARENT is set, the tree is
// attached to that trace instead of starting a new one.
package traces
