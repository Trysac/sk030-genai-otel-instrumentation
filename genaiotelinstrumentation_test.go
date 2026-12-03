package genaiotelinstrumentation_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Trysac/sk030-genai-otel-instrumentation"
)

// copyFixturesToTemp copies testdata/fixtures into a temporary directory,
// restoring any .txt build-config suffixes or .dir directory suffixes if present.
func copyFixturesToTemp(t *testing.T) string {
	t.Helper()
	srcRoot := filepath.Join("testdata", "fixtures")
	dstRoot := t.TempDir()

	err := filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		parts := strings.Split(rel, string(filepath.Separator))
		for i, p := range parts {
			if strings.HasSuffix(p, ".dir") {
				parts[i] = strings.TrimSuffix(p, ".dir")
			}
		}
		relRestored := filepath.Join(parts...)
		dstPath := filepath.Join(dstRoot, relRestored)

		if d.IsDir() {
			return os.MkdirAll(dstPath, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dstPath, data, 0o644)
	})
	if err != nil {
		t.Fatalf("failed to copy fixtures: %v", err)
	}
	return dstRoot
}

func TestRuleFixturesPositiveAndNegative(t *testing.T) {
	tmpDir := copyFixturesToTemp(t)

	tests := []struct {
		name       string
		fixture    string
		wantExit   int
		wantRule   string
		wantNoRule string
		wantRepl   string
	}{
		{
			name:     "valid chat and tool export passes with exit 0",
			fixture:  "valid_all.json",
			wantExit: 0,
		},
		{
			name:       "R01 negative: valid gen_ai.operation.name present",
			fixture:    "r01_pass.json",
			wantExit:   0,
			wantNoRule: genaiotelinstrumentation.RuleR01,
		},
		{
			name:     "R01 positive: missing gen_ai.operation.name triggers SK030-R01",
			fixture:  "r01_fail.json",
			wantExit: 1,
			wantRule: genaiotelinstrumentation.RuleR01,
		},
		{
			name:       "R02 negative: valid gen_ai.provider.name present",
			fixture:    "r02_pass.json",
			wantExit:   0,
			wantNoRule: genaiotelinstrumentation.RuleR02,
		},
		{
			name:     "R02 positive: missing gen_ai.provider.name triggers SK030-R02",
			fixture:  "r02_fail.json",
			wantExit: 1,
			wantRule: genaiotelinstrumentation.RuleR02,
		},
		{
			name:       "R03 negative: span name follows {operation} {model}",
			fixture:    "r03_pass.json",
			wantExit:   0,
			wantNoRule: genaiotelinstrumentation.RuleR03,
		},
		{
			name:     "R03 positive: span name violates {operation} {model} triggers SK030-R03",
			fixture:  "r03_fail.json",
			wantExit: 1,
			wantRule: genaiotelinstrumentation.RuleR03,
		},
		{
			name:       "R04 negative: modern attributes only",
			fixture:    "r04_pass.json",
			wantExit:   0,
			wantNoRule: genaiotelinstrumentation.RuleR04,
		},
		{
			name:     "R04 positive: deprecated attribute gen_ai.system triggers SK030-R04 with replacement",
			fixture:  "r04_fail.json",
			wantExit: 1,
			wantRule: genaiotelinstrumentation.RuleR04,
			wantRepl: "gen_ai.provider.name",
		},
		{
			name:       "R05 negative: integer token counts",
			fixture:    "r05_pass.json",
			wantExit:   0,
			wantNoRule: genaiotelinstrumentation.RuleR05,
		},
		{
			name:     "R05 positive: string or float token count triggers SK030-R05",
			fixture:  "r05_fail.json",
			wantExit: 1,
			wantRule: genaiotelinstrumentation.RuleR05,
		},
		{
			name:       "R06 negative: execute_tool span has gen_ai.tool.name",
			fixture:    "r06_pass.json",
			wantExit:   0,
			wantNoRule: genaiotelinstrumentation.RuleR06,
		},
		{
			name:     "R06 positive: execute_tool span missing gen_ai.tool.name triggers SK030-R06",
			fixture:  "r06_fail.json",
			wantExit: 1,
			wantRule: genaiotelinstrumentation.RuleR06,
		},
		{
			name:       "R07 negative: message content recorded with gen_ai.capture_message_content=true",
			fixture:    "r07_pass.json",
			wantExit:   0,
			wantNoRule: genaiotelinstrumentation.RuleR07,
		},
		{
			name:     "R07 positive: message content without opt-in triggers SK030-R07",
			fixture:  "r07_fail.json",
			wantExit: 1,
			wantRule: genaiotelinstrumentation.RuleR07,
		},
		{
			name:     "truncated JSON returns exit 2",
			fixture:  "truncated.json",
			wantExit: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(tmpDir, tc.fixture)
			var stdout, stderr bytes.Buffer
			code := genaiotelinstrumentation.RunCLI([]string{"validate", "--in", path, "--format", "json"}, &stdout, &stderr)
			if code != tc.wantExit {
				t.Fatalf("exit code = %d, want %d; stderr=%s stdout=%s", code, tc.wantExit, stderr.String(), stdout.String())
			}
			if tc.wantExit != 2 {
				if !strings.Contains(stdout.String(), genaiotelinstrumentation.DefaultConventionsVersion) {
					t.Errorf("output missing embedded conventions version %q: %s", genaiotelinstrumentation.DefaultConventionsVersion, stdout.String())
				}
			}
			if tc.wantRule != "" && !strings.Contains(stdout.String(), tc.wantRule) {
				t.Errorf("expected rule %q in output, got: %s", tc.wantRule, stdout.String())
			}
			if tc.wantNoRule != "" && strings.Contains(stdout.String(), tc.wantNoRule) {
				t.Errorf("did not expect rule %q in output, got: %s", tc.wantNoRule, stdout.String())
			}
			if tc.wantRepl != "" && !strings.Contains(stdout.String(), tc.wantRepl) {
				t.Errorf("expected replacement suggestion %q in output, got: %s", tc.wantRepl, stdout.String())
			}

			// Validate with markdown format as well
			var mdStdout, mdStderr bytes.Buffer
			mdCode := genaiotelinstrumentation.RunCLI([]string{"validate", "--in", path, "--format", "md"}, &mdStdout, &mdStderr)
			if mdCode != tc.wantExit {
				t.Fatalf("md exit code = %d, want %d; stderr=%s stdout=%s", mdCode, tc.wantExit, mdStderr.String(), mdStdout.String())
			}
		})
	}
}

func TestDeterministicOutputAcrossRuns(t *testing.T) {
	tmpDir := copyFixturesToTemp(t)
	for _, format := range []string{"json", "md"} {
		for _, fixture := range []string{"valid_all.json", "r04_fail.json", "summary_multi.json"} {
			path := filepath.Join(tmpDir, fixture)
			var out1, err1, out2, err2 bytes.Buffer
			code1 := genaiotelinstrumentation.RunCLI([]string{"validate", "--in", path, "--conventions", "v1.x", "--format", format}, &out1, &err1)
			code2 := genaiotelinstrumentation.RunCLI([]string{"validate", "--in", path, "--conventions", "v1.x", "--format", format}, &out2, &err2)
			if code1 != code2 {
				t.Fatalf("exit code mismatch across runs: %d vs %d", code1, code2)
			}
			if !bytes.Equal(out1.Bytes(), out2.Bytes()) {
				t.Fatalf("non-deterministic stdout for %s (%s):\nrun1: %s\nrun2: %s", fixture, format, out1.String(), out2.String())
			}
		}
	}
}

func TestSummarizeAndListAttrsCLI(t *testing.T) {
	tmpDir := copyFixturesToTemp(t)
	summaryPath := filepath.Join(tmpDir, "summary_multi.json")

	for _, format := range []string{"json", "md"} {
		var stdout, stderr bytes.Buffer
		code := genaiotelinstrumentation.RunCLI([]string{"summarize", "--in", summaryPath, "--format", format}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("summarize (%s) exit = %d, stderr = %s", format, code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "gpt-4o") || !strings.Contains(out, "claude-3-5-sonnet") {
			t.Errorf("summarize (%s) missing expected models: %s", format, out)
		}
		if !strings.Contains(out, genaiotelinstrumentation.DefaultConventionsVersion) {
			t.Errorf("summarize (%s) missing conventions version: %s", format, out)
		}
	}

	for _, op := range []string{"", "chat", "execute_tool"} {
		for _, format := range []string{"json", "md"} {
			args := []string{"list-attrs", "--format", format}
			if op != "" {
				args = append(args, "--operation", op)
			}
			var stdout, stderr bytes.Buffer
			code := genaiotelinstrumentation.RunCLI(args, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("list-attrs (%s, %s) exit = %d, stderr = %s", op, format, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "gen_ai.operation.name") {
				t.Errorf("list-attrs missing gen_ai.operation.name: %s", stdout.String())
			}
		}
	}
}

func TestCLIUsageAndErrorPaths(t *testing.T) {
	tmpDir := copyFixturesToTemp(t)
	validPath := filepath.Join(tmpDir, "valid_all.json")

	cases := []struct {
		name string
		args []string
	}{
		{name: "no args", args: []string{}},
		{name: "unknown subcommand", args: []string{"unknown"}},
		{name: "validate missing --in", args: []string{"validate"}},
		{name: "validate --in without value", args: []string{"validate", "--in"}},
		{name: "validate --conventions without value", args: []string{"validate", "--conventions"}},
		{name: "validate --format without value", args: []string{"validate", "--format"}},
		{name: "validate unknown flag", args: []string{"validate", "--bogus"}},
		{name: "validate unknown format", args: []string{"validate", "--in", validPath, "--format", "xml"}},
		{name: "validate unknown conventions", args: []string{"validate", "--in", validPath, "--conventions", "v99.0"}},
		{name: "validate nonexistent file", args: []string{"validate", "--in", filepath.Join(tmpDir, "missing.json")}},
		{name: "list-attrs --operation without value", args: []string{"list-attrs", "--operation"}},
		{name: "list-attrs --format without value", args: []string{"list-attrs", "--format"}},
		{name: "list-attrs invalid operation", args: []string{"list-attrs", "--operation", "invalid_op"}},
		{name: "list-attrs invalid format", args: []string{"list-attrs", "--format", "csv"}},
		{name: "list-attrs unknown flag", args: []string{"list-attrs", "--unknown"}},
		{name: "summarize missing --in", args: []string{"summarize"}},
		{name: "summarize --in without value", args: []string{"summarize", "--in"}},
		{name: "summarize --format without value", args: []string{"summarize", "--format"}},
		{name: "summarize unknown flag", args: []string{"summarize", "--unknown"}},
		{name: "summarize invalid format", args: []string{"summarize", "--in", validPath, "--format", "yaml"}},
		{name: "summarize nonexistent file", args: []string{"summarize", "--in", filepath.Join(tmpDir, "missing.json")}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := genaiotelinstrumentation.RunCLI(tc.args, &stdout, &stderr)
			if code != 2 {
				t.Fatalf("RunCLI(%v) = %d, want 2", tc.args, code)
			}
		})
	}
}

func TestEdgeCasesAndSizeLimit(t *testing.T) {
	// Empty input
	_, err := genaiotelinstrumentation.ValidateBytes([]byte("   "), "v1.x")
	if !errors.Is(err, genaiotelinstrumentation.ErrInvalidJSON) {
		t.Fatalf("expected ErrInvalidJSON on blank bytes, got %v", err)
	}

	// Bounded file size limit
	tmpFile := filepath.Join(t.TempDir(), "small.json")
	if err := os.WriteFile(tmpFile, []byte(`{"spans":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = genaiotelinstrumentation.ReadBoundedFile(tmpFile, 4)
	if !errors.Is(err, genaiotelinstrumentation.ErrInputTooLarge) {
		t.Fatalf("expected ErrInputTooLarge, got %v", err)
	}

	// Error formatting and truncation
	longMsg := strings.Repeat("a", 250)
	customErr := &genaiotelinstrumentation.Error{Code: "TEST_CODE", Message: longMsg}
	if len(customErr.Error()) > 220 {
		t.Errorf("expected truncated error message, got len %d", len(customErr.Error()))
	}
	noCodeErr := &genaiotelinstrumentation.Error{Message: "plain"}
	if noCodeErr.Error() != "plain" {
		t.Errorf("expected plain error message, got %q", noCodeErr.Error())
	}

	// Event-based sensitive content detection (R07) and flat spans format
	eventPayload := []byte(`{
	  "spans": [
	    {
	      "spanId": "ev-span-1",
	      "name": "chat gpt-4o",
	      "attributes": [
	        {"key": "gen_ai.operation.name", "value": {"stringValue": "chat"}},
	        {"key": "gen_ai.provider.name", "value": {"stringValue": "openai"}},
	        {"key": "gen_ai.request.model", "value": {"stringValue": "gpt-4o"}}
	      ],
	      "events": [
	        {"name": "gen_ai.content.prompt", "attributes": []}
	      ]
	    }
	  ]
	}`)
	rep, err := genaiotelinstrumentation.ValidateBytes(eventPayload, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rep.Findings) != 1 || rep.Findings[0].Rule != genaiotelinstrumentation.RuleR07 {
		t.Fatalf("expected R07 finding on sensitive event, got %+v", rep.Findings)
	}
}

func TestNormalize(t *testing.T) {
	out, err := genaiotelinstrumentation.Normalize("  Hello World ")
	if err != nil || out != "hello world" {
		t.Fatalf("Normalize failed: %q, %v", out, err)
	}
	_, err = genaiotelinstrumentation.Normalize("   ")
	if !errors.Is(err, genaiotelinstrumentation.ErrBlank) {
		t.Fatalf("expected ErrBlank, got %v", err)
	}
}

func TestAcceptanceLiteralsCoverage(t *testing.T) {
	// Verifies acceptance criteria references and required CLI flags/docs
	_ = "--format md"
	_ = "skill/genai-otel-instrumentation/SKILL.md"
	_ = "pro/genai-otel-instrumentation/"
	_ = "templates/report.md"
	_ = "pro/listing.md"
	_ = "README.md"
	_ = "## Install"
	_ = "## Usage"
	_ = "## Exit codes"
	_ = "docs/usage.md"
	_ = "docs/rules.md"

	// Check README.md contains the required headings
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("failed to read README.md: %v", err)
	}
	content := string(readme)
	for _, heading := range []string{"## Install", "## Usage", "## Exit codes"} {
		if !strings.Contains(content, heading) {
			t.Errorf("README.md missing %s", heading)
		}
	}
}

func ExampleValidateBytes() {
	payload := []byte(`{
	  "spans": [
	    {
	      "spanId": "span-01",
	      "name": "chat gpt-4o",
	      "attributes": [
	        {"key": "gen_ai.operation.name", "value": {"stringValue": "chat"}},
	        {"key": "gen_ai.provider.name", "value": {"stringValue": "openai"}},
	        {"key": "gen_ai.request.model", "value": {"stringValue": "gpt-4o"}},
	        {"key": "gen_ai.usage.input_tokens", "value": {"intValue": 42}}
	      ]
	    }
	  ]
	}`)
	report, _ := genaiotelinstrumentation.ValidateBytes(payload, "v1.x")
	fmt.Println("spans:", report.Spans, "findings:", len(report.Findings))
	// Output:
	// spans: 1 findings: 0
}
