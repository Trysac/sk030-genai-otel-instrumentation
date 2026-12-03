# Architecture

`genai-otel-instrumentation` (`package genaiotelinstrumentation`) is structured as a pure, deterministic Go library with a thin CLI entry point in `cmd/genai-otel`.

## Components

1. **Embedded Conventions Table**: Stores versioned attribute specifications and deprecated attribute mappings.
2. **Bounded OTLP JSON Parser**: Reads OTLP JSON trace exports with a strict 10 MiB input cap (`DefaultMaxInputBytes`).
3. **Rule Engine (`SK030-R01` .. `SK030-R07`)**: Evaluates each span deterministically and sorts findings.
4. **Summary Aggregator**: Computes per-model and per-operation span, error, and token counts.