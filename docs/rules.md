# Validation Rules

All rules validate exported OTLP JSON spans against the embedded OpenTelemetry GenAI semantic conventions table (`v1.29.0 (2025-02-01)`).

## SK030-R01 — Missing `gen_ai.operation.name`

- **What**: Detects GenAI spans that omit `gen_ai.operation.name` or set it to an empty/non-string value.
- **Why**: Every GenAI span must identify its operation (`chat`, `text_completion`, `embeddings`, or `execute_tool`) so backends can group and aggregate traces consistently.
- **Fix**: Set the string attribute `gen_ai.operation.name` on the span (for example, `"chat"` or `"execute_tool"`).
- **Heuristic caveat**: Every span present in the inspected OTLP export is treated as a candidate GenAI span; filter non-GenAI spans before exporting if your trace file mixes unrelated HTTP or database spans.

## SK030-R02 — Missing `gen_ai.provider.name`

- **What**: Detects spans missing the non-empty string attribute `gen_ai.provider.name`.
- **Why**: Identifying the provider (`openai`, `anthropic`, `gcp.gemini`, `aws.bedrock`, etc.) is required by OpenTelemetry GenAI conventions to distinguish vendor latency and failure rates.
- **Fix**: Add `gen_ai.provider.name` with the lowercase vendor identifier.
- **Heuristic caveat**: Does not enforce a closed enum of vendor names so self-hosted or custom model gateways remain valid.

## SK030-R03 — Span name does not match `{operation} {model}`

- **What**: Verifies that the span name follows `{operation} {model}` for model calls (or `{operation} {tool_name}` for `execute_tool` spans).
- **Why**: Low-cardinality, predictable span names prevent metric explosion and make trace waterfalls readable across teams.
- **Fix**: Name model spans `"{gen_ai.operation.name} {gen_ai.request.model}"` (e.g., `"chat gpt-4o"`) and tool spans `"execute_tool {gen_ai.tool.name}"`.
- **Heuristic caveat**: Requires a two-token space-separated name matching the operation and target attribute when those attributes are present.

## SK030-R04 — Deprecated GenAI attribute used

- **What**: Flags deprecated semantic convention keys such as `gen_ai.system`, `gen_ai.usage.prompt_tokens`, `gen_ai.usage.completion_tokens`, `gen_ai.prompt`, `gen_ai.completion`, and legacy `llm.*` attributes.
- **Why**: Early drafts of the GenAI conventions renamed several attributes; mixing legacy and modern keys fragments queries.
- **Fix**: Replace the deprecated key with the `replacement` field reported in the finding (for example, replace `gen_ai.system` with `gen_ai.provider.name`, and `gen_ai.usage.prompt_tokens` with `gen_ai.usage.input_tokens`).
- **Heuristic caveat**: Both the deprecated attribute and its modern replacement may coexist during migration; R04 still reports the legacy key until removed.

## SK030-R05 — Non-integer token usage attribute

- **What**: Checks that `gen_ai.usage.input_tokens` and `gen_ai.usage.output_tokens`, when present, carry an integer value (`intValue`).
- **Why**: Token counters are summed and bucketed in histograms; string or floating-point values break aggregation pipelines.
- **Fix**: Emit token counts as 64-bit integers (`intValue` in OTLP JSON).
- **Heuristic caveat**: OTLP JSON protobuf encodings represent 64-bit integers either as JSON numbers or numeric strings inside `intValue`; both are accepted if they parse as base-10 integers.

## SK030-R06 — Tool span missing `gen_ai.tool.name`

- **What**: Detects tool execution spans (`gen_ai.operation.name == "execute_tool"` or spans carrying `gen_ai.tool.*` attributes) that lack `gen_ai.tool.name`.
- **Why**: Without `gen_ai.tool.name`, operators cannot tell which function or tool failed or caused high latency.
- **Fix**: Set `gen_ai.tool.name` to the registered function or tool identifier.
- **Heuristic caveat**: Triggered only on spans identified as tool invocations.

## SK030-R07 — Message content recorded without explicit opt-in

- **What**: Flags spans or span events containing prompt, completion, or tool argument/result payloads (`gen_ai.input.messages`, `gen_ai.output.messages`, `gen_ai.prompt`, `gen_ai.completion`, `gen_ai.content.prompt`, `gen_ai.content.completion`, `gen_ai.tool.call.arguments`, `gen_ai.tool.call.result`) unless `gen_ai.capture_message_content=true` is present on the span.
- **Why**: Prompts and completions frequently contain PII or confidential user input; OpenTelemetry GenAI conventions require message capture to be disabled by default and enabled only via explicit opt-in.
- **Fix**: Omit message content attributes by default, or add the boolean attribute `gen_ai.capture_message_content: true` when content recording has been explicitly approved.
- **Heuristic caveat**: Checks only for the presence of sensitive attribute/event keys and the opt-in indicator; it does not inspect string values for PII patterns.
