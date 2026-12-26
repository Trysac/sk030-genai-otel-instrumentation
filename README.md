# genai-otel-instrumentation

Developers building LLM applications often face inconsistent span names and attributes across teams. This utility validates OTLP JSON exports against OpenTelemetry GenAI semantic conventions to ensure observability standardization.

## Install

```bash
go install github.com/Trysac/sk030-genai-otel-instrumentation/cmd/genai-otel@latest
```

## Use it in an agent

The skill is the folder `skill/genai-otel-instrumentation/`. Copy it to where your agent looks for skills; for Claude Code:

```sh
git clone --depth 1 https://github.com/Trysac/sk030-genai-otel-instrumentation.git
mkdir -p ~/.claude/skills
cp -r sk030-genai-otel-instrumentation/skill/genai-otel-instrumentation ~/.claude/skills/
```

Start a new session and ask for the task ("Instrument my LLM calls with OpenTelemetry.") or call it by name: `/genai-otel-instrumentation`.

## Usage

```go
import "github.com/Trysac/sk030-genai-otel-instrumentation"

report, err := genaiotelinstrumentation.ValidateBytes(otlpJSON, "v1.x")
if err != nil {
	log.Fatal(err)
}
out, _ := genaiotelinstrumentation.FormatValidationReport(report, "json")
fmt.Print(out)
```

## Public API
- `ValidateBytes([]byte, string) (*Report, error)`: Validates trace JSON.
- `ListAttributes(string) []Attribute`: Lists convention attributes.
- `Summarize([]byte) (*Summary, error)`: Aggregates metrics.

## Exit codes
| Code | Meaning |
|---|---|
| 0 | No findings detected |
| 1 | Semantic convention findings detected |
| 2 | Usage error or invalid input |

## Why not an alternative?
Existing generic OTel linters lack GenAI-specific semantic awareness. This tool provides dedicated, versioned validation without external dependencies.

See [Security Policy](docs/SECURITY.md).