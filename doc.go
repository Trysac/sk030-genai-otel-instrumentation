// Package genaiotelinstrumentation is a small, dependency-free Go library: Instrument LLM calls and tool calls with OpenTelemetry GenAI semantic conventions, and validate span names and attributes from exported OTLP JSON
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package genaiotelinstrumentation
