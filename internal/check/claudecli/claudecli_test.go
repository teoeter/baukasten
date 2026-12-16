package claudecli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"software-factory-components/internal/check"
)

var request = check.JudgeRequest{
	Rubric:    "# Rubric\nNo implementation terms.",
	Artifacts: []check.Artifact{{Path: "specs/a.md", Content: "The customer pays."}},
}

// stub replaces the CLI and records how it was called.
type stub struct {
	out   string
	err   error
	bin   string
	args  []string
	stdin string
}

func (s *stub) judge() Judge {
	return Judge{exec: func(_ context.Context, bin string, args []string, stdin string) ([]byte, error) {
		s.bin, s.args, s.stdin = bin, args, stdin
		return []byte(s.out), s.err
	}}
}

func TestEvaluateReturnsTheStructuredVerdict(t *testing.T) {
	s := &stub{out: `{"is_error":false,"result":"ignored","structured_output":{"score":0.9,"findings":[{"artifact":"specs/a.md","criterion":"c","message":"m"}]}}`}

	verdict, err := s.judge().Evaluate(context.Background(), request)

	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if verdict.Score != 0.9 || len(verdict.Findings) != 1 || verdict.Findings[0].Message != "m" {
		t.Errorf("verdict = %+v", verdict)
	}
}

func TestEvaluateCallsTheCLIInHeadlessStructuredMode(t *testing.T) {
	s := &stub{out: `{"is_error":false,"structured_output":{"score":1,"findings":[]}}`}

	if _, err := s.judge().Evaluate(context.Background(), request); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if s.bin != "claude" {
		t.Errorf("bin = %q, want claude", s.bin)
	}
	for _, flag := range []string{"-p", "--no-session-persistence", "--json-schema", "--system-prompt"} {
		if !slices.Contains(s.args, flag) {
			t.Errorf("args lack %s: %v", flag, s.args)
		}
	}
	if i := slices.Index(s.args, "--output-format"); i < 0 || s.args[i+1] != "json" {
		t.Errorf("args lack --output-format json: %v", s.args)
	}
	if i := slices.Index(s.args, "--tools"); i < 0 || s.args[i+1] != "" {
		t.Errorf("args lack --tools \"\": %v", s.args)
	}
	if slices.Contains(s.args, "--model") {
		t.Errorf("args set --model without a model in the request: %v", s.args)
	}
	if !strings.Contains(s.stdin, "No implementation terms.") || !strings.Contains(s.stdin, "specs/a.md") || !strings.Contains(s.stdin, "The customer pays.") {
		t.Errorf("prompt lacks the rubric or the artifact:\n%s", s.stdin)
	}
}

func TestEvaluatePassesTheModelAndBinaryWhenSet(t *testing.T) {
	s := &stub{out: `{"is_error":false,"structured_output":{"score":1,"findings":[]}}`}
	judge := s.judge()
	judge.Bin = "/opt/claude"
	withModel := request
	withModel.Model = "haiku"

	if _, err := judge.Evaluate(context.Background(), withModel); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if s.bin != "/opt/claude" {
		t.Errorf("bin = %q", s.bin)
	}
	if i := slices.Index(s.args, "--model"); i < 0 || s.args[i+1] != "haiku" {
		t.Errorf("args lack --model haiku: %v", s.args)
	}
}

func TestEvaluateFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		stub    *stub
		wantErr string
	}{
		{"CLI could not run", &stub{err: errors.New("executable not found")}, "executable not found"},
		{"output is not JSON", &stub{out: "Welcome to Claude"}, "not JSON"},
		{"CLI reports an error", &stub{out: `{"is_error":true,"result":"rate limited"}`}, "rate limited"},
		{"no structured output", &stub{out: `{"is_error":false,"result":"some prose"}`}, "no structured verdict"},
		{"null structured output", &stub{out: `{"is_error":false,"structured_output":null}`}, "no structured verdict"},
		{"verdict of the wrong shape", &stub{out: `{"is_error":false,"structured_output":{"score":"high"}}`}, "verdict"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.stub.judge().Evaluate(context.Background(), request)

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}
