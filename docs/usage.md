# Usage Guide

`genai-otel` is a deterministic command-line utility that validates OpenTelemetry OTLP JSON trace exports against embedded GenAI semantic conventions (`v1.29.0 (2025-02-01)`), lists registered GenAI attributes, and summarizes trace exports by model, operation, and error status.

It performs no network calls, reads no environment variables, and never executes analyzed code.

## Commands

### `validate`

Validates an OTLP JSON file against rules `SK030-R01` through `SK030-R07`.

```bash
genai-otel validate --in <path> [--conventions v1.x] [--format json|md]
```

Flags:
- `--in <path>` (required): Path to the exported OTLP JSON trace file (maximum 10 MiB).
- `--conventions <version>` (optional, default `v1.x`): Semantic conventions version (`v1.x` or `v1.29.0`).
- `--format <json|md>` (optional, default `json`): Output format (`json` or `md`).

### `list-attrs`

Prints the embedded GenAI semantic conventions attribute table.

```bash
genai-otel list-attrs [--operation chat|execute_tool] [--format json|md]
```

Flags:
- `--operation <op>` (optional): Filter attributes by operation (`chat`, `execute_tool`, `text_completion`, or `embeddings`).
- `--format <json|md>` (optional, default `json`): Output format (`json` or `md`).

### `summarize`

Aggregates span counts, error counts, and token totals grouped by model and operation.

```bash
genai-otel summarize --in <path> [--format json|md]
```

Flags:
- `--in <path>` (required): Path to the exported OTLP JSON trace file.
- `--format <json|md>` (optional, default `json`): Output format (`json` or `md`).

## Exit codes

- `0`: Command completed with zero findings.
- `1`: `validate` completed and detected one or more rule violations.
- `2`: Invalid CLI arguments, unsupported flag values, unreadable file, or malformed JSON input.
