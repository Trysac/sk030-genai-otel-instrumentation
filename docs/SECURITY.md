# Security Model

## Threat Model
- **Untrusted Trace Inputs**: The parser strictly enforces a 10 MiB limit on input size (`DefaultMaxInputBytes`). Files exceeding this or containing malformed OTLP JSON return typed errors.
- **Privacy**: Rule SK030-R07 flags message content present in traces unless `gen_ai.capture_message_content=true` is explicitly set, preventing accidental PII/prompt leakage.
- **System Integrity**: The tool does not perform network I/O, does not read environment variables, and does not execute any external binaries or scripts.