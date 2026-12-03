// Command genai-otel validates OpenTelemetry GenAI semantic conventions on OTLP JSON exports.
package main

import (
	"os"

	"github.com/Trysac/sk030-genai-otel-instrumentation"
)

func main() {
	os.Exit(genaiotelinstrumentation.RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}
