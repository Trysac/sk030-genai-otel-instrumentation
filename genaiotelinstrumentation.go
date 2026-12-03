package genaiotelinstrumentation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// DefaultConventionsVersion is the embedded OpenTelemetry GenAI semantic conventions version and date.
const DefaultConventionsVersion = "v1.29.0 (2025-02-01)"

// DefaultMaxInputBytes is the maximum payload size accepted by ParseExport and File readers (10 MiB).
const DefaultMaxInputBytes = 10 * 1024 * 1024

// Rule identifiers implemented by the validator.
const (
	RuleR01 = "SK030-R01"
	RuleR02 = "SK030-R02"
	RuleR03 = "SK030-R03"
	RuleR04 = "SK030-R04"
	RuleR05 = "SK030-R05"
	RuleR06 = "SK030-R06"
	RuleR07 = "SK030-R07"
)

// Error codes returned by Error.Code.
const (
	ErrCodeInputTooLarge      = "INPUT_TOO_LARGE"
	ErrCodeInvalidJSON        = "INVALID_JSON"
	ErrCodeInvalidUsage       = "INVALID_USAGE"
	ErrCodeUnknownConventions = "UNKNOWN_CONVENTIONS"
)

// Error is the base structured error for genaiotelinstrumentation.
type Error struct {
	Code    string
	Message string
	Err     error
}

// Error returns a formatted error message capped to safe lengths.
func (e *Error) Error() string {
	msg := e.Message
	if len(msg) > 200 {
		msg = msg[:200]
	}
	if e.Code == "" {
		return msg
	}
	return e.Code + ": " + msg
}

// Unwrap returns the underlying error if present.
func (e *Error) Unwrap() error {
	return e.Err
}

// Sentinel errors for errors.Is inspection.
var (
	ErrInputTooLarge      = &Error{Code: ErrCodeInputTooLarge, Message: "input exceeds size limit"}
	ErrInvalidJSON        = &Error{Code: ErrCodeInvalidJSON, Message: "invalid OTLP JSON payload"}
	ErrInvalidUsage       = &Error{Code: ErrCodeInvalidUsage, Message: "invalid command or flag usage"}
	ErrUnknownConventions = &Error{Code: ErrCodeUnknownConventions, Message: "unsupported conventions version"}
)

// AttributeSpec describes a semantic convention attribute in the embedded table.
type AttributeSpec struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Requirement string   `json:"requirement"`
	Operations  []string `json:"operations"`
	Description string   `json:"description"`
}

// DeprecatedSpec describes a deprecated attribute and its replacement.
type DeprecatedSpec struct {
	Name        string `json:"name"`
	Replacement string `json:"replacement"`
	Reason      string `json:"reason"`
}

var embeddedAttributes = []AttributeSpec{
	{
		Name:        "gen_ai.operation.name",
		Type:        "string",
		Requirement: "required",
		Operations:  []string{"chat", "text_completion", "embeddings", "execute_tool"},
		Description: "The name of the operation being performed (e.g. chat, execute_tool).",
	},
	{
		Name:        "gen_ai.provider.name",
		Type:        "string",
		Requirement: "required",
		Operations:  []string{"chat", "text_completion", "embeddings"},
		Description: "The generative AI provider identifier (e.g. openai, anthropic).",
	},
	{
		Name:        "gen_ai.request.model",
		Type:        "string",
		Requirement: "conditionally_required",
		Operations:  []string{"chat", "text_completion", "embeddings"},
		Description: "The name of the GenAI model a request is being made to.",
	},
	{
		Name:        "gen_ai.response.model",
		Type:        "string",
		Requirement: "recommended",
		Operations:  []string{"chat", "text_completion", "embeddings"},
		Description: "The name of the model that generated the response.",
	},
	{
		Name:        "gen_ai.usage.input_tokens",
		Type:        "int",
		Requirement: "recommended",
		Operations:  []string{"chat", "text_completion", "embeddings"},
		Description: "The number of tokens used in the GenAI input (prompt).",
	},
	{
		Name:        "gen_ai.usage.output_tokens",
		Type:        "int",
		Requirement: "recommended",
		Operations:  []string{"chat", "text_completion"},
		Description: "The number of tokens used in the GenAI response (completion).",
	},
	{
		Name:        "gen_ai.tool.name",
		Type:        "string",
		Requirement: "required",
		Operations:  []string{"execute_tool"},
		Description: "The name of the tool utilized by the agent or model.",
	},
	{
		Name:        "gen_ai.tool.call.id",
		Type:        "string",
		Requirement: "recommended",
		Operations:  []string{"execute_tool"},
		Description: "The unique identifier of the tool call invocation.",
	},
	{
		Name:        "gen_ai.capture_message_content",
		Type:        "boolean",
		Requirement: "opt_in",
		Operations:  []string{"chat", "text_completion", "execute_tool"},
		Description: "Explicit opt-in indicator permitting recording of sensitive prompt or completion messages.",
	},
}

var deprecatedAttributes = func() map[string]string {
	m := make(map[string]string)
	pairs := [][2]string{
		{"gen_ai.system", "gen_ai.provider.name"},
		{"gen_ai.usage.prompt_tokens", "gen_ai.usage.input_tokens"},
		{"gen_ai.usage.completion_tokens", "gen_ai.usage.output_tokens"},
		{"gen_ai.prompt", "gen_ai.input.messages"},
		{"gen_ai.completion", "gen_ai.output.messages"},
		{"llm.model_name", "gen_ai.request.model"},
		{"llm.token_count.prompt", "gen_ai.usage.input_tokens"},
		{"llm.token_count.completion", "gen_ai.usage.output_tokens"},
	}
	for _, p := range pairs {
		m[p[0]] = p[1]
	}
	return m
}()

var sensitiveContentKeys = map[string]bool{
	"gen_ai.prompt":              true,
	"gen_ai.completion":          true,
	"gen_ai.input.messages":      true,
	"gen_ai.output.messages":     true,
	"gen_ai.content.prompt":      true,
	"gen_ai.content.completion":  true,
	"gen_ai.user.message":        true,
	"gen_ai.assistant.message":   true,
	"gen_ai.system.message":      true,
	"gen_ai.tool.call.arguments": true,
	"gen_ai.tool.call.result":    true,
}

var sensitiveEventNames = map[string]bool{
	"gen_ai.content.prompt":     true,
	"gen_ai.content.completion": true,
	"gen_ai.user.message":       true,
	"gen_ai.assistant.message":  true,
	"gen_ai.system.message":     true,
	"gen_ai.tool.message":       true,
	"gen_ai.choice":             true,
}

// SupportedConventions check whether the provided conventions flag is supported.
func SupportedConventions(version string) (string, error) {
	v := strings.TrimSpace(version)
	if v == "" || v == "v1.x" || v == "v1.29.0" || v == DefaultConventionsVersion {
		return DefaultConventionsVersion, nil
	}
	return "", &Error{
		Code:    ErrCodeUnknownConventions,
		Message: fmt.Sprintf("unsupported conventions version %q (supported: v1.x, v1.29.0)", v),
		Err:     ErrUnknownConventions,
	}
}

// ListAttributes returns the semantic convention attributes filtered by operation.
// If operation is empty, all registered attributes are returned in deterministic order.
func ListAttributes(operation string) ([]AttributeSpec, error) {
	op := strings.TrimSpace(operation)
	if op != "" && op != "chat" && op != "execute_tool" && op != "text_completion" && op != "embeddings" {
		return nil, &Error{
			Code:    ErrCodeInvalidUsage,
			Message: fmt.Sprintf("unsupported operation filter %q (expected chat or execute_tool)", op),
			Err:     ErrInvalidUsage,
		}
	}
	var out []AttributeSpec
	for _, spec := range embeddedAttributes {
		if op == "" {
			out = append(out, spec)
			continue
		}
		for _, allowed := range spec.Operations {
			if allowed == op {
				out = append(out, spec)
				break
			}
		}
	}
	return out, nil
}

// Finding represents a single rule violation on a span.
type Finding struct {
	Rule        string `json:"rule"`
	SpanID      string `json:"span_id"`
	SpanName    string `json:"span_name"`
	Attr        string `json:"attr"`
	Severity    string `json:"severity"`
	Message     string `json:"message"`
	Replacement string `json:"replacement,omitempty"`
}

// ValidationReport is the result of validating an OTLP JSON export.
type ValidationReport struct {
	Conventions string    `json:"conventions"`
	Spans       int       `json:"spans"`
	ValidSpans  int       `json:"valid_spans"`
	Findings    []Finding `json:"findings"`
}

// ModelCount holds summary counts for a specific model name.
type ModelCount struct {
	Model        string `json:"model"`
	Spans        int    `json:"spans"`
	Errors       int    `json:"errors"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
}

// OperationCount holds summary counts for a specific operation name.
type OperationCount struct {
	Operation string `json:"operation"`
	Spans     int    `json:"spans"`
	Errors    int    `json:"errors"`
}

// SummaryReport is the result of summarizing an OTLP JSON export.
type SummaryReport struct {
	Conventions string           `json:"conventions"`
	TotalSpans  int              `json:"total_spans"`
	TotalErrors int              `json:"total_errors"`
	Models      []ModelCount     `json:"models"`
	Operations  []OperationCount `json:"operations"`
}

// Internal OTLP JSON representation supporting both standard OTLP and flat span lists.
type otlpExport struct {
	ResourceSpans []otlpResourceSpan `json:"resourceSpans"`
	Spans         []otlpSpan         `json:"spans"`
}

type otlpResourceSpan struct {
	ScopeSpans []otlpScopeSpan `json:"scopeSpans"`
}

type otlpScopeSpan struct {
	Spans []otlpSpan `json:"spans"`
}

type otlpSpan struct {
	TraceID    string          `json:"traceId"`
	SpanID     string          `json:"spanId"`
	Name       string          `json:"name"`
	Attributes []otlpKeyValue  `json:"attributes"`
	Events     []otlpEvent     `json:"events"`
	Status     *otlpSpanStatus `json:"status,omitempty"`
}

type otlpEvent struct {
	Name       string         `json:"name"`
	Attributes []otlpKeyValue `json:"attributes"`
}

type otlpSpanStatus struct {
	Code    json.RawMessage `json:"code"`
	Message string          `json:"message"`
}

type otlpKeyValue struct {
	Key   string        `json:"key"`
	Value otlpAttrValue `json:"value"`
}

type otlpAttrValue struct {
	StringValue *string         `json:"stringValue,omitempty"`
	IntValue    json.RawMessage `json:"intValue,omitempty"`
	DoubleValue *float64        `json:"doubleValue,omitempty"`
	BoolValue   *bool           `json:"boolValue,omitempty"`
	ArrayValue  json.RawMessage `json:"arrayValue,omitempty"`
	KvlistValue json.RawMessage `json:"kvlistValue,omitempty"`
}

type attrKind int

const (
	kindEmpty attrKind = iota
	kindString
	kindInt
	kindDouble
	kindBool
	kindComplex
)

type parsedAttr struct {
	Key       string
	Kind      attrKind
	StringVal string
	IntVal    int64
	BoolVal   bool
}

// ReadBoundedFile reads a file up to maxBytes.
func ReadBoundedFile(path string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxInputBytes
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, &Error{
			Code:    ErrCodeInvalidJSON,
			Message: fmt.Sprintf("cannot open input file: %v", err),
			Err:     ErrInvalidJSON,
		}
	}
	defer f.Close()

	limited := io.LimitReader(f, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, &Error{
			Code:    ErrCodeInvalidJSON,
			Message: fmt.Sprintf("cannot read input file: %v", err),
			Err:     ErrInvalidJSON,
		}
	}
	if int64(len(data)) > maxBytes {
		return nil, &Error{
			Code:    ErrCodeInputTooLarge,
			Message: fmt.Sprintf("input exceeds maximum size of %d bytes", maxBytes),
			Err:     ErrInputTooLarge,
		}
	}
	return data, nil
}

func parseOTLP(data []byte) ([]otlpSpan, error) {
	if int64(len(data)) > DefaultMaxInputBytes {
		return nil, &Error{
			Code:    ErrCodeInputTooLarge,
			Message: fmt.Sprintf("input exceeds maximum size of %d bytes", DefaultMaxInputBytes),
			Err:     ErrInputTooLarge,
		}
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, &Error{
			Code:    ErrCodeInvalidJSON,
			Message: "empty JSON input",
			Err:     ErrInvalidJSON,
		}
	}
	var export otlpExport
	if err := json.Unmarshal(trimmed, &export); err != nil {
		return nil, &Error{
			Code:    ErrCodeInvalidJSON,
			Message: fmt.Sprintf("failed to parse OTLP JSON: %v", err),
			Err:     ErrInvalidJSON,
		}
	}
	var spans []otlpSpan
	for _, rs := range export.ResourceSpans {
		for _, ss := range rs.ScopeSpans {
			spans = append(spans, ss.Spans...)
		}
	}
	if len(spans) == 0 && len(export.Spans) > 0 {
		spans = append(spans, export.Spans...)
	}
	return spans, nil
}

func extractAttr(kv otlpKeyValue) parsedAttr {
	pa := parsedAttr{Key: kv.Key, Kind: kindEmpty}
	v := kv.Value
	if v.StringValue != nil {
		pa.Kind = kindString
		pa.StringVal = *v.StringValue
		return pa
	}
	if len(v.IntValue) > 0 && string(v.IntValue) != "null" {
		raw := strings.TrimSpace(string(v.IntValue))
		if strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"") {
			unquoted := strings.Trim(raw, "\"")
			if iv, err := strconv.ParseInt(unquoted, 10, 64); err == nil {
				pa.Kind = kindInt
				pa.IntVal = iv
				return pa
			}
			pa.Kind = kindString
			pa.StringVal = unquoted
			return pa
		}
		if iv, err := strconv.ParseInt(raw, 10, 64); err == nil {
			pa.Kind = kindInt
			pa.IntVal = iv
			return pa
		}
		pa.Kind = kindDouble
		return pa
	}
	if v.DoubleValue != nil {
		pa.Kind = kindDouble
		return pa
	}
	if v.BoolValue != nil {
		pa.Kind = kindBool
		pa.BoolVal = *v.BoolValue
		return pa
	}
	if (len(v.ArrayValue) > 0 && string(v.ArrayValue) != "null") || (len(v.KvlistValue) > 0 && string(v.KvlistValue) != "null") {
		pa.Kind = kindComplex
		return pa
	}
	return pa
}

// ValidateBytes validates raw OTLP JSON bytes against the given conventions version.
func ValidateBytes(data []byte, conventions string) (*ValidationReport, error) {
	convVersion, err := SupportedConventions(conventions)
	if err != nil {
		return nil, err
	}
	spans, err := parseOTLP(data)
	if err != nil {
		return nil, err
	}

	report := &ValidationReport{
		Conventions: convVersion,
		Spans:       len(spans),
		Findings:    []Finding{},
	}

	validCount := 0
	for idx, sp := range spans {
		spanID := sp.SpanID
		if spanID == "" {
			spanID = fmt.Sprintf("span-%d", idx+1)
		}
		spanFindings := validateSpan(sp, spanID)
		if len(spanFindings) == 0 {
			validCount++
		} else {
			report.Findings = append(report.Findings, spanFindings...)
		}
	}
	report.ValidSpans = validCount

	sort.SliceStable(report.Findings, func(i, j int) bool {
		if report.Findings[i].SpanID != report.Findings[j].SpanID {
			return report.Findings[i].SpanID < report.Findings[j].SpanID
		}
		if report.Findings[i].Rule != report.Findings[j].Rule {
			return report.Findings[i].Rule < report.Findings[j].Rule
		}
		return report.Findings[i].Attr < report.Findings[j].Attr
	})

	return report, nil
}

func validateSpan(sp otlpSpan, spanID string) []Finding {
	var findings []Finding
	attrMap := make(map[string]parsedAttr, len(sp.Attributes))
	var attrOrder []parsedAttr
	for _, kv := range sp.Attributes {
		pa := extractAttr(kv)
		attrMap[pa.Key] = pa
		attrOrder = append(attrOrder, pa)
	}

	// Rule SK030-R04: Deprecated attributes
	for _, pa := range attrOrder {
		if repl, deprecated := deprecatedAttributes[pa.Key]; deprecated {
			findings = append(findings, Finding{
				Rule:        RuleR04,
				SpanID:      spanID,
				SpanName:    sp.Name,
				Attr:        pa.Key,
				Severity:    "error",
				Message:     fmt.Sprintf("attribute %q is deprecated; replace with %q", pa.Key, repl),
				Replacement: repl,
			})
		}
	}

	// Rule SK030-R01: Missing gen_ai.operation.name
	opAttr, hasOp := attrMap["gen_ai.operation.name"]
	opName := strings.TrimSpace(opAttr.StringVal)
	if !hasOp || opAttr.Kind != kindString || opName == "" {
		findings = append(findings, Finding{
			Rule:     RuleR01,
			SpanID:   spanID,
			SpanName: sp.Name,
			Attr:     "gen_ai.operation.name",
			Severity: "error",
			Message:  "span is missing required attribute gen_ai.operation.name",
		})
	}

	// Determine if tool span
	isToolSpan := opName == "execute_tool" || strings.HasPrefix(sp.Name, "execute_tool")
	for k := range attrMap {
		if strings.HasPrefix(k, "gen_ai.tool.") {
			isToolSpan = true
			break
		}
	}

	// Rule SK030-R02: Missing gen_ai.provider.name
	provAttr, hasProv := attrMap["gen_ai.provider.name"]
	if !hasProv || provAttr.Kind != kindString || strings.TrimSpace(provAttr.StringVal) == "" {
		findings = append(findings, Finding{
			Rule:     RuleR02,
			SpanID:   spanID,
			SpanName: sp.Name,
			Attr:     "gen_ai.provider.name",
			Severity: "error",
			Message:  "span is missing required attribute gen_ai.provider.name",
		})
	}

	// Rule SK030-R06: Tool span missing gen_ai.tool.name
	if isToolSpan {
		toolNameAttr, hasToolName := attrMap["gen_ai.tool.name"]
		if !hasToolName || toolNameAttr.Kind != kindString || strings.TrimSpace(toolNameAttr.StringVal) == "" {
			findings = append(findings, Finding{
				Rule:     RuleR06,
				SpanID:   spanID,
				SpanName: sp.Name,
				Attr:     "gen_ai.tool.name",
				Severity: "error",
				Message:  "tool execution span is missing required attribute gen_ai.tool.name",
			})
		}
	}

	// Rule SK030-R03: Span name does not follow "{operation} {target}"
	if !isValidSpanName(sp.Name, opName, attrMap) {
		expected := expectedSpanName(opName, attrMap)
		findings = append(findings, Finding{
			Rule:     RuleR03,
			SpanID:   spanID,
			SpanName: sp.Name,
			Attr:     "span.name",
			Severity: "error",
			Message:  fmt.Sprintf("span name %q does not match semantic convention pattern %q", sp.Name, expected),
		})
	}

	// Rule SK030-R05: Usage token attributes with non-integer type
	for _, tokenKey := range []string{"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens"} {
		if tokAttr, ok := attrMap[tokenKey]; ok {
			if tokAttr.Kind != kindInt {
				findings = append(findings, Finding{
					Rule:     RuleR05,
					SpanID:   spanID,
					SpanName: sp.Name,
					Attr:     tokenKey,
					Severity: "error",
					Message:  fmt.Sprintf("token usage attribute %q must have an integer value", tokenKey),
				})
			}
		}
	}

	// Rule SK030-R07: Message content present without explicit opt-in indicator
	optIn := hasMessageOptIn(attrMap)
	if !optIn {
		var leakedAttr string
		for _, pa := range attrOrder {
			if sensitiveContentKeys[pa.Key] {
				leakedAttr = pa.Key
				break
			}
		}
		if leakedAttr == "" {
			for _, ev := range sp.Events {
				if sensitiveEventNames[ev.Name] {
					leakedAttr = "event:" + ev.Name
					break
				}
				for _, ekv := range ev.Attributes {
					if sensitiveContentKeys[ekv.Key] {
						leakedAttr = ekv.Key
						break
					}
				}
				if leakedAttr != "" {
					break
				}
			}
		}
		if leakedAttr != "" {
			findings = append(findings, Finding{
				Rule:     RuleR07,
				SpanID:   spanID,
				SpanName: sp.Name,
				Attr:     leakedAttr,
				Severity: "error",
				Message:  fmt.Sprintf("sensitive message content in %q recorded without opt-in indicator gen_ai.capture_message_content=true", leakedAttr),
			})
		}
	}

	return findings
}

func hasMessageOptIn(attrMap map[string]parsedAttr) bool {
	for _, key := range []string{"gen_ai.capture_message_content", "gen_ai.content.capturing", "otel.instrumentation.genai.capture_message_content"} {
		if a, ok := attrMap[key]; ok {
			if a.Kind == kindBool && a.BoolVal {
				return true
			}
			if a.Kind == kindString && strings.EqualFold(strings.TrimSpace(a.StringVal), "true") {
				return true
			}
		}
	}
	return false
}

func expectedSpanName(opName string, attrMap map[string]parsedAttr) string {
	op := opName
	if op == "" {
		op = "{operation}"
	}
	if op == "execute_tool" {
		if tn, ok := attrMap["gen_ai.tool.name"]; ok && strings.TrimSpace(tn.StringVal) != "" {
			return op + " " + strings.TrimSpace(tn.StringVal)
		}
		return op + " {tool_name}"
	}
	if m, ok := attrMap["gen_ai.request.model"]; ok && strings.TrimSpace(m.StringVal) != "" {
		return op + " " + strings.TrimSpace(m.StringVal)
	}
	if m, ok := attrMap["gen_ai.response.model"]; ok && strings.TrimSpace(m.StringVal) != "" {
		return op + " " + strings.TrimSpace(m.StringVal)
	}
	return op + " {model}"
}

func isValidSpanName(spanName, opName string, attrMap map[string]parsedAttr) bool {
	parts := strings.Split(strings.TrimSpace(spanName), " ")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	if opName != "" && parts[0] != opName {
		return false
	}
	if opName == "execute_tool" {
		if tn, ok := attrMap["gen_ai.tool.name"]; ok && strings.TrimSpace(tn.StringVal) != "" {
			return parts[1] == strings.TrimSpace(tn.StringVal)
		}
		return true
	}
	if reqModel, ok := attrMap["gen_ai.request.model"]; ok && strings.TrimSpace(reqModel.StringVal) != "" {
		return parts[1] == strings.TrimSpace(reqModel.StringVal)
	}
	if respModel, ok := attrMap["gen_ai.response.model"]; ok && strings.TrimSpace(respModel.StringVal) != "" {
		return parts[1] == strings.TrimSpace(respModel.StringVal)
	}
	return true
}

// SummarizeBytes aggregates model, operation, token, and error counts from an OTLP JSON export.
func SummarizeBytes(data []byte) (*SummaryReport, error) {
	spans, err := parseOTLP(data)
	if err != nil {
		return nil, err
	}

	modelMap := make(map[string]*ModelCount)
	opMap := make(map[string]*OperationCount)
	totalErrors := 0

	for _, sp := range spans {
		attrMap := make(map[string]parsedAttr, len(sp.Attributes))
		for _, kv := range sp.Attributes {
			pa := extractAttr(kv)
			attrMap[pa.Key] = pa
		}

		isErr := isSpanError(sp, attrMap)
		if isErr {
			totalErrors++
		}

		op := strings.TrimSpace(attrMap["gen_ai.operation.name"].StringVal)
		if op == "" {
			op = "unknown"
		}
		oc, ok := opMap[op]
		if !ok {
			oc = &OperationCount{Operation: op}
			opMap[op] = oc
		}
		oc.Spans++
		if isErr {
			oc.Errors++
		}

		model := strings.TrimSpace(attrMap["gen_ai.request.model"].StringVal)
		if model == "" {
			model = strings.TrimSpace(attrMap["gen_ai.response.model"].StringVal)
		}
		if model == "" {
			if op == "execute_tool" {
				model = "(tool)"
			} else {
				model = "unknown"
			}
		}
		mc, ok := modelMap[model]
		if !ok {
			mc = &ModelCount{Model: model}
			modelMap[model] = mc
		}
		mc.Spans++
		if isErr {
			mc.Errors++
		}
		if inTok, ok := attrMap["gen_ai.usage.input_tokens"]; ok && inTok.Kind == kindInt {
			mc.InputTokens += inTok.IntVal
		}
		if outTok, ok := attrMap["gen_ai.usage.output_tokens"]; ok && outTok.Kind == kindInt {
			mc.OutputTokens += outTok.IntVal
		}
	}

	var models []ModelCount
	for _, v := range modelMap {
		models = append(models, *v)
	}
	sort.Slice(models, func(i, j int) bool {
		return models[i].Model < models[j].Model
	})

	var operations []OperationCount
	for _, v := range opMap {
		operations = append(operations, *v)
	}
	sort.Slice(operations, func(i, j int) bool {
		return operations[i].Operation < operations[j].Operation
	})

	return &SummaryReport{
		Conventions: DefaultConventionsVersion,
		TotalSpans:  len(spans),
		TotalErrors: totalErrors,
		Models:      models,
		Operations:  operations,
	}, nil
}

func isSpanError(sp otlpSpan, attrMap map[string]parsedAttr) bool {
	if errType, ok := attrMap["error.type"]; ok && strings.TrimSpace(errType.StringVal) != "" {
		return true
	}
	if sp.Status != nil && len(sp.Status.Code) > 0 {
		raw := strings.Trim(strings.TrimSpace(string(sp.Status.Code)), "\"")
		if raw == "2" || strings.EqualFold(raw, "STATUS_CODE_ERROR") || strings.EqualFold(raw, "ERROR") {
			return true
		}
	}
	return false
}

// FormatValidationReport renders a ValidationReport in "json" or "md" format.
func FormatValidationReport(r *ValidationReport, format string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		f = "json"
	}
	switch f {
	case "json":
		buf, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return "", err
		}
		return string(buf) + "\n", nil
	case "md":
		var sb strings.Builder
		sb.WriteString("# GenAI OpenTelemetry Validation Report\n\n")
		sb.WriteString(fmt.Sprintf("- **Conventions**: `%s`\n", r.Conventions))
		sb.WriteString(fmt.Sprintf("- **Total Spans**: %d\n", r.Spans))
		sb.WriteString(fmt.Sprintf("- **Valid Spans**: %d\n", r.ValidSpans))
		sb.WriteString(fmt.Sprintf("- **Findings**: %d\n\n", len(r.Findings)))
		if len(r.Findings) == 0 {
			sb.WriteString("No findings detected.\n")
			return sb.String(), nil
		}
		sb.WriteString("| Rule | Span ID | Span Name | Attribute | Message |\n")
		sb.WriteString("|---|---|---|---|---|\n")
		for _, fn := range r.Findings {
			sb.WriteString(fmt.Sprintf("| `%s` | `%s` | `%s` | `%s` | %s |\n",
				fn.Rule, fn.SpanID, fn.SpanName, fn.Attr, fn.Message))
		}
		return sb.String(), nil
	default:
		return "", &Error{
			Code:    ErrCodeInvalidUsage,
			Message: fmt.Sprintf("unsupported output format %q (expected json or md)", format),
			Err:     ErrInvalidUsage,
		}
	}
}

// FormatAttributesList renders the attribute table in "json" or "md" format.
func FormatAttributesList(attrs []AttributeSpec, format string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		f = "json"
	}
	payload := struct {
		Conventions string          `json:"conventions"`
		Attributes  []AttributeSpec `json:"attributes"`
	}{
		Conventions: DefaultConventionsVersion,
		Attributes:  attrs,
	}
	switch f {
	case "json":
		buf, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return "", err
		}
		return string(buf) + "\n", nil
	case "md":
		var sb strings.Builder
		sb.WriteString("# OpenTelemetry GenAI Semantic Conventions Attributes\n\n")
		sb.WriteString(fmt.Sprintf("- **Conventions**: `%s`\n\n", DefaultConventionsVersion))
		sb.WriteString("| Attribute | Type | Requirement | Operations | Description |\n")
		sb.WriteString("|---|---|---|---|---|\n")
		for _, a := range attrs {
			sb.WriteString(fmt.Sprintf("| `%s` | `%s` | `%s` | `%s` | %s |\n",
				a.Name, a.Type, a.Requirement, strings.Join(a.Operations, ", "), a.Description))
		}
		return sb.String(), nil
	default:
		return "", &Error{
			Code:    ErrCodeInvalidUsage,
			Message: fmt.Sprintf("unsupported output format %q (expected json or md)", format),
			Err:     ErrInvalidUsage,
		}
	}
}

// FormatSummaryReport renders a SummaryReport in "json" or "md" format.
func FormatSummaryReport(s *SummaryReport, format string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		f = "json"
	}
	switch f {
	case "json":
		buf, err := json.MarshalIndent(s, "", "  ")
		if err != nil {
			return "", err
		}
		return string(buf) + "\n", nil
	case "md":
		var sb strings.Builder
		sb.WriteString("# GenAI Trace Summary Report\n\n")
		sb.WriteString(fmt.Sprintf("- **Conventions**: `%s`\n", s.Conventions))
		sb.WriteString(fmt.Sprintf("- **Total Spans**: %d\n", s.TotalSpans))
		sb.WriteString(fmt.Sprintf("- **Total Errors**: %d\n\n", s.TotalErrors))
		sb.WriteString("## By Model\n\n")
		sb.WriteString("| Model | Spans | Errors | Input Tokens | Output Tokens |\n")
		sb.WriteString("|---|---|---|---|---|\n")
		for _, m := range s.Models {
			sb.WriteString(fmt.Sprintf("| `%s` | %d | %d | %d | %d |\n",
				m.Model, m.Spans, m.Errors, m.InputTokens, m.OutputTokens))
		}
		sb.WriteString("\n## By Operation\n\n")
		sb.WriteString("| Operation | Spans | Errors |\n")
		sb.WriteString("|---|---|---|\n")
		for _, o := range s.Operations {
			sb.WriteString(fmt.Sprintf("| `%s` | %d | %d |\n",
				o.Operation, o.Spans, o.Errors))
		}
		return sb.String(), nil
	default:
		return "", &Error{
			Code:    ErrCodeInvalidUsage,
			Message: fmt.Sprintf("unsupported output format %q (expected json or md)", format),
			Err:     ErrInvalidUsage,
		}
	}
}

// RunCLI executes the CLI command with given arguments and writes output to stdout/stderr.
// It returns exit code 0 (success, no findings), 1 (findings detected), or 2 (usage or JSON error).
func RunCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: genai-otel <validate|list-attrs|summarize> [flags]")
		return 2
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "validate":
		return runValidate(rest, stdout, stderr)
	case "list-attrs":
		return runListAttrs(rest, stdout, stderr)
	case "summarize":
		return runSummarize(rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q (expected validate, list-attrs, or summarize)\n", sub)
		return 2
	}
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	var inPath string
	conventions := "v1.x"
	format := "json"

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--in":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "flag --in requires a file path")
				return 2
			}
			inPath = args[i+1]
			i++
		case "--conventions":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "flag --conventions requires a version argument")
				return 2
			}
			conventions = args[i+1]
			i++
		case "--format":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "flag --format requires json or md")
				return 2
			}
			format = args[i+1]
			i++
		default:
			fmt.Fprintf(stderr, "unknown flag %q for validate\n", args[i])
			return 2
		}
	}

	if strings.TrimSpace(inPath) == "" {
		fmt.Fprintln(stderr, "validate requires --in <file>")
		return 2
	}

	data, err := ReadBoundedFile(inPath, DefaultMaxInputBytes)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	report, err := ValidateBytes(data, conventions)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	out, err := FormatValidationReport(report, format)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	fmt.Fprint(stdout, out)
	if len(report.Findings) > 0 {
		return 1
	}
	return 0
}

func runListAttrs(args []string, stdout, stderr io.Writer) int {
	var operation string
	format := "json"

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--operation":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "flag --operation requires a value")
				return 2
			}
			operation = args[i+1]
			i++
		case "--format":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "flag --format requires json or md")
				return 2
			}
			format = args[i+1]
			i++
		default:
			fmt.Fprintf(stderr, "unknown flag %q for list-attrs\n", args[i])
			return 2
		}
	}

	attrs, err := ListAttributes(operation)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	out, err := FormatAttributesList(attrs, format)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	fmt.Fprint(stdout, out)
	return 0
}

func runSummarize(args []string, stdout, stderr io.Writer) int {
	var inPath string
	format := "json"

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--in":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "flag --in requires a file path")
				return 2
			}
			inPath = args[i+1]
			i++
		case "--format":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "flag --format requires json or md")
				return 2
			}
			format = args[i+1]
			i++
		default:
			fmt.Fprintf(stderr, "unknown flag %q for summarize\n", args[i])
			return 2
		}
	}

	if strings.TrimSpace(inPath) == "" {
		fmt.Fprintln(stderr, "summarize requires --in <file>")
		return 2
	}

	data, err := ReadBoundedFile(inPath, DefaultMaxInputBytes)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	summary, err := SummarizeBytes(data)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	out, err := FormatSummaryReport(summary, format)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}

	fmt.Fprint(stdout, out)
	return 0
}

// ErrBlank is retained for backward compatibility with template consumers.
var ErrBlank = errors.New("genaiotelinstrumentation: input is blank")

// Normalize trims surrounding whitespace and lower-cases text.
func Normalize(text string) (string, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", ErrBlank
	}
	return strings.ToLower(trimmed), nil
}
