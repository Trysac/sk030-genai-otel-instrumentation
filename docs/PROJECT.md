# Project record

## Objective
Validate LLM call and tool call instrumentation against OpenTelemetry GenAI semantic conventions using exported OTLP JSON.

## Scope
- Embedding versioned semantic convention rules (SK030-R01 to SK030-R07).
- CLI validation of trace exports.
- Summary generation by model and operation.

## Out of Scope
- Telemetry transmission or backend integration.
- Dashboarding or visualization.
- Auto-instrumentation of specific agent frameworks.

## Timeline
- 2026: Repository created.

## Effort metrics

| Metric | Value |
|---|---|
| Tokens (input / output) | 1253521 / 38750 |
| Hours (human) | pending measurement |
| Cost (USD) | 1.0101 |

## Factory run sk030 (measured from API usage)

| Date (UTC) | Phase | Model | Batch | Input | Output | Cache write | Cache read | Cost (USD) |
|---|---|---|---|---|---|---|---|---|
| 2026-12-03 | generation | google/gemini-4-argon | yes | 6795 | 34053 | 0 | 0 | 0.7082 |
| 2026-12-03 | fix-1 | google/gemini-3.8-flash | no | 40340 | 500 | 0 | 69033 | 0.0373 |
| 2026-12-03 | fix-2 | google/gemini-3.8-flash | no | 144295 | 2180 | 0 | 508687 | 0.1545 |
| 2026-12-03 | audit | google/gemini-3.8-flash | no | 101245 | 593 | 0 | 377635 | 0.1065 |
| 2026-12-03 | docs | google/gemini-3.1-flash-lite | no | 5491 | 1424 | 0 | 0 | 0.0035 |

Total: $1.0101. Prices: vertex line, as measured by its adapter. Providers serve the current version of each model id, so the date tells which version answered; versions, launch stages and price sources per line are in the factory's model register (docs/MODELS.md).
