# Testing Strategy

- **Coverage**: Every rule (SK030-R01 to SK030-R07) is covered by one positive (`_pass.json`) and one negative (`_fail.json`) fixture under `testdata/fixtures/`.
- **Execution**: CLI tests execute `genai-otel` against temporary directories containing fixtures to verify end-to-end compliance.
- **Determinism**: The implementation guarantees byte-identical output across multiple runs for the same input using consistent map iteration.