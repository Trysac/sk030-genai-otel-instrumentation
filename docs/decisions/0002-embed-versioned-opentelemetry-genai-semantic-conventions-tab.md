# Embed versioned OpenTelemetry GenAI semantic conventions table for offline deterministic OTLP JSON validation

Status: accepted (generated, pending human review)

## Context

Applications using LLMs and tool calls emit OpenTelemetry traces with inconsistent span names, legacy attributes, non-integer token counters, and accidental prompt PII leaks. Validating OTLP JSON exports in CI and agent workflows requires deterministic execution without network access or environment variable reads.

## Decision

Embed the dated OpenTelemetry GenAI semantic conventions table (v1.29.0, 2025-02-01) directly in package genaiotelinstrumentation and implement a bounded OTLP JSON parser, rules SK030-R01 through SK030-R07, a model/operation summarizer, and standalone POSIX sh/awk scripts for the Lite and Pro skill bundles.

## Consequences

Validation, attribute listing, and trace summarization run completely offline with byte-identical JSON and Markdown output across runs, zero external dependencies, and strict 10 MiB input bounds.
