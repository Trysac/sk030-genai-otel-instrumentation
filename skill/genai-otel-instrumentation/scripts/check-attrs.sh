#!/bin/sh
# Lite POSIX validator for OpenTelemetry GenAI OTLP JSON exports.
# Usage: check-attrs.sh <otlp-export.json>

if [ "$#" -ne 1 ]; then
  echo "usage: check-attrs.sh <otlp-export.json>" >&2
  exit 2
fi

file="$1"
if [ ! -f "$file" ] || [ ! -r "$file" ]; then
  echo "$file:1: ERROR cannot read input file" >&2
  exit 2
fi

# Check basic JSON structure (non-empty and balanced braces)
awk '
BEGIN {
  opens = 0
  closes = 0
  nonspace = 0
}
{
  line = $0
  if (line ~ /[^ 	
]/) {
    nonspace = 1
  }
  s = line
  while (match(s, /\{/)) {
    opens++
    s = substr(s, RSTART + 1)
  }
  s = line
  while (match(s, /\}/)) {
    closes++
    s = substr(s, RSTART + 1)
  }
}
END {
  if (nonspace == 0 || opens == 0 || opens != closes) {
    exit 2
  }
}
' "$file"

if [ "$?" -ne 0 ]; then
  echo "$file:1: ERROR malformed or truncated OTLP JSON" >&2
  exit 2
fi

awk -v fname="$file" '
BEGIN {
  findings = 0
  has_op = 0
  has_prov = 0
  op_line = 1
}
{
  if ($0 ~ /"gen_ai\.operation\.name"/) {
    has_op = 1
  }
  if ($0 ~ /"gen_ai\.provider\.name"/) {
    has_prov = 1
  }
  if ($0 ~ /"gen_ai\.system"/) {
    printf "%s:%d: SK030-R04 attribute gen_ai.system is deprecated; replace with gen_ai.provider.name\n", fname, NR
    findings++
  }
  if ($0 ~ /"gen_ai\.usage\.prompt_tokens"/) {
    printf "%s:%d: SK030-R04 attribute gen_ai.usage.prompt_tokens is deprecated; replace with gen_ai.usage.input_tokens\n", fname, NR
    findings++
  }
  if ($0 ~ /"gen_ai\.usage\.completion_tokens"/) {
    printf "%s:%d: SK030-R04 attribute gen_ai.usage.completion_tokens is deprecated; replace with gen_ai.usage.output_tokens\n", fname, NR
    findings++
  }
}
END {
  if (has_op == 0) {
    printf "%s:%d: SK030-R01 span is missing required attribute gen_ai.operation.name\n", fname, op_line
    findings++
  }
  if (has_prov == 0) {
    printf "%s:%d: SK030-R02 span is missing required attribute gen_ai.provider.name\n", fname, op_line
    findings++
  }
  if (findings > 0) {
    exit 1
  }
  exit 0
}
' "$file"
exit "$?"
