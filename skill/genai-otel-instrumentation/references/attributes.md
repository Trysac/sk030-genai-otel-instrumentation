# OpenTelemetry GenAI Semantic Conventions Checklist (v1.29.0 — 2025-02-01)

## Span Naming Pattern

- **Model invocations**: `{gen_ai.operation.name} {gen_ai.request.model}` (for example, `chat gpt-4o` or `embeddings text-embedding-3-small`).
- **Tool executions**: `execute_tool {gen_ai.tool.name}` (for example, `execute_tool get_weather`).

## Core Attributes Table

| Attribute | Type | Requirement | Operations | Description |
|---|---|---|---|---|
| `gen_ai.operation.name` | `string` | Required (`SK030-R01`) | `chat`, `text_completion`, `embeddings`, `execute_tool` | Operation performed by the span. |
| `gen_ai.provider.name` | `string` | Required (`SK030-R02`) | `chat`, `text_completion`, `embeddings`, `execute_tool` | Provider identifier (`openai`, `anthropic`, `gcp.gemini`). |
| `gen_ai.request.model` | `string` | Conditionally Required (`SK030-R03`) | `chat`, `text_completion`, `embeddings` | Target model name requested by caller. |
| `gen_ai.response.model` | `string` | Recommended | `chat`, `text_completion`, `embeddings` | Actual model name returned by provider. |
| `gen_ai.usage.input_tokens` | `int` | Recommended (`SK030-R05`) | `chat`, `text_completion`, `embeddings` | Input/prompt token count (must be integer). |
| `gen_ai.usage.output_tokens` | `int` | Recommended (`SK030-R05`) | `chat`, `text_completion` | Output/completion token count (must be integer). |
| `gen_ai.tool.name` | `string` | Required on tools (`SK030-R06`) | `execute_tool` | Identifier of the executed tool. |
| `gen_ai.tool.call.id` | `string` | Recommended | `execute_tool` | Unique tool invocation ID. |
| `gen_ai.capture_message_content` | `boolean` | Opt-in (`SK030-R07`) | `chat`, `text_completion`, `execute_tool` | Must be `true` before recording prompts or completions. |

## Deprecated Attributes (`SK030-R04`)

| Deprecated Key | Replacement |
|---|---|
| `gen_ai.system` | `gen_ai.provider.name` |
| `gen_ai.usage.prompt_tokens` | `gen_ai.usage.input_tokens` |
| `gen_ai.usage.completion_tokens` | `gen_ai.usage.output_tokens` |
| `gen_ai.prompt` | `gen_ai.input.messages` (requires opt-in) |
| `gen_ai.completion` | `gen_ai.output.messages` (requires opt-in) |
