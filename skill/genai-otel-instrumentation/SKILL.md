---
name: genai-otel-instrumentation
description: "Instrument LLM and tool calls with OpenTelemetry GenAI semantic conventions and validate exported OTLP JSON. Use when adding tracing to an LLM app or checking span names and attributes."
metadata:
  version: "1.0.0"
---

# GenAI OpenTelemetry Instrumentation (Lite)

Guide the coding agent to instrument LLM calls and tool calls using OpenTelemetry GenAI semantic conventions (`v1.29.0 (2025-02-01)`) and validate exported OTLP JSON trace files.

## When to Use

Activate this skill when the user asks to:
- "Instrument my LLM calls with OpenTelemetry"
- "Add spans for tool calls"
- "Do my attributes comply with GenAI semantic conventions?"
- "Validate this OTLP export"

## When NOT to use

- Cost analysis of LLM usage: use llm-finops on exported usage logs.
- Setting up the collector, backend or dashboards: the skill covers span names and attributes, not observability infrastructure.
- Personal data in prompts captured in spans: review logging of sensitive fields with pii-in-logs-review.
- Evaluating answer quality: instrumentation shows what happened; use skill-evals or agent-trajectory-evals to judge it.
- Live validation against a running service: the checker reads exported OTLP JSON only.

## Agent Workflow

1. **Detect language and OpenTelemetry SDK**: Identify the project's language and existing OpenTelemetry tracing setup.
2. **Locate LLM and tool invocation points**: Find every model chat/completion call and tool execution handler.
3. **Apply the semantic convention span pattern**: Use `references/attributes.md` to name spans `{operation} {model}` (or `execute_tool {tool_name}`) and set required `gen_ai.*` attributes.
4. **Enforce privacy by default**: Do not record prompt or completion message contents unless the user explicitly opts in with `gen_ai.capture_message_content=true`.
5. **Generate a test OTLP JSON export**: Export a sample trace to a local JSON file.
6. **Validate the export**: Run `scripts/check-attrs.sh <export.json>` (or `genai-otel validate --in <export.json>`).
7. **Remediate findings**: Fix any missing, deprecated, or mis-typed attributes and document the conventions version (`v1.29.0 (2025-02-01)`).

## Running the Lite Validation Script

The Lite skill includes a standalone POSIX script that requires no compiled binary:

```sh
sh scripts/check-attrs.sh path/to/otlp-export.json
```

### Output Format and Exit Codes

Findings are printed one per line as:

```text
file:line: RULE message
```

- Exit `0`: No findings detected.
- Exit `1`: One or more semantic convention violations found.
- Exit `2`: Usage error or unreadable/invalid JSON file.
