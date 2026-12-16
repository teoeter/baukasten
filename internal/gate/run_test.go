package gate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
)

// fakeRunner returns a canned outcome per check id and records what it ran.
type fakeRunner struct {
	outcomes map[string]check.Outcome
	requests []check.Request
}

func (f *fakeRunner) Run(_ context.Context, req check.Request) check.Outcome {
	f.requests = append(f.requests, req)
	return f.outcomes[req.Spec.ID]
}

func (f *fakeRunner) ran() string {
	var ids []string
	for _, r := range f.requests {
		ids = append(ids, r.Spec.ID)
	}
	return strings.Join(ids, ",")
}

var (
	pass = check.Outcome{Passed: true}
	fail = check.Outcome{Passed: false, Findings: []check.Finding{{Artifact: "specs/a.md", Message: "bad"}}}
)

func planned(id, typ, onFail string) PlannedCheck {
	return PlannedCheck{
		Spec:   check.Spec{Package: "demo", PackageDir: "/pkgs/demo", ID: id, Check: contract.Component{Type: typ, Artifacts: []string{"specs/*.md"}}},
		OnFail: onFail,
	}
}

// workspaceWithSpecs holds two files so artifact expansion has something to find.
func workspaceWithSpecs(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	for _, name := range []string{"specs/b.md", "specs/a.md"} {
		path := filepath.Join(ws, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func statuses(r Result) string {
	var parts []string
	for _, c := range r.Checks {
		parts = append(parts, c.Check+"="+string(c.Status))
	}
	return strings.Join(parts, " ")
}

func TestRunPassesWhenEveryCheckPasses(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": pass}}
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block"), planned("j", "judge", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Judge: judges})

	if !result.Passed() || result.Loop != "inner" || result.Step != "verify" {
		t.Errorf("result = %+v, want a pass at inner/verify", result)
	}
	if got := statuses(result); got != "v=pass j=pass" {
		t.Errorf("statuses = %s", got)
	}
}

func TestRunHandsRunnersSortedArtifactsAndTheAddress(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": pass}}
	ws := workspaceWithSpecs(t)
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block")}}

	Run(context.Background(), ws, plan, Runners{Validator: validators})

	req := validators.requests[0]
	if strings.Join(req.Artifacts, ",") != "specs/a.md,specs/b.md" {
		t.Errorf("artifacts = %v, want sorted specs/a.md, specs/b.md", req.Artifacts)
	}
	if req.Workspace != ws || req.Loop != "inner" || req.Step != "verify" || req.Spec.PackageDir != "/pkgs/demo" {
		t.Errorf("request = %+v", req)
	}
}

func TestRunABlockingValidatorFailureFailsTheGateAndSkipsJudges(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v1": fail, "v2": pass}}
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{
		planned("v1", "validator", "block"), planned("v2", "validator", "block"), planned("j", "judge", "block"),
	}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Judge: judges})

	if result.Passed() {
		t.Error("gate passed despite a blocking validator failure")
	}
	if got := statuses(result); got != "v1=fail v2=pass j=skipped" {
		t.Errorf("statuses = %s, want every validator run and the judge skipped", got)
	}
	if judges.ran() != "" {
		t.Errorf("judge runner was called for %s", judges.ran())
	}
	if len(result.Checks[0].Findings) != 1 || result.Checks[0].Findings[0].Message != "bad" {
		t.Errorf("findings = %+v", result.Checks[0].Findings)
	}
}

func TestRunAFailureUnderWarnIsReportedButDoesNotFailTheGateOrSkipJudges(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": fail}}
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "warn"), planned("j", "judge", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Judge: judges})

	if !result.Passed() {
		t.Error("gate failed on a warn-only failure")
	}
	if got := statuses(result); got != "v=warn j=pass" {
		t.Errorf("statuses = %s", got)
	}
}

func TestRunABlockingJudgeFailureFailsTheGate(t *testing.T) {
	score := 0.4
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": {Passed: false, Score: &score}}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("j", "judge", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Judge: judges})

	if result.Passed() || result.Checks[0].Status != check.StatusFail {
		t.Errorf("result = %+v, want a failed gate", result)
	}
	if result.Checks[0].Score == nil || *result.Checks[0].Score != 0.4 {
		t.Errorf("score = %v, want 0.4", result.Checks[0].Score)
	}
}

func TestRunACheckThatErrorsFailsTheGate(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": {Err: errors.New("validator timed out")}}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators})

	if result.Passed() {
		t.Error("gate passed although a blocking check errored")
	}
	if c := result.Checks[0]; c.Status != check.StatusError || c.Error != "validator timed out" {
		t.Errorf("check = %+v, want status error with the message", c)
	}
}

func TestRunACheckWithNoArtifactsFailsWithoutRunning(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block")}}

	result := Run(context.Background(), t.TempDir(), plan, Runners{Validator: validators})

	if result.Passed() || validators.ran() != "" {
		t.Errorf("passed=%v ran=%q, want a failure without running the validator", result.Passed(), validators.ran())
	}
	c := result.Checks[0]
	if c.Status != check.StatusFail || len(c.Findings) != 1 || !strings.Contains(c.Findings[0].Message, "no artifacts matched") {
		t.Errorf("check = %+v", c)
	}
}

func TestRunAnEmptyPlanPasses(t *testing.T) {
	result := Run(context.Background(), t.TempDir(), Plan{Address: verify}, Runners{})

	if !result.Passed() || result.Checks == nil || len(result.Checks) != 0 {
		t.Errorf("result = %+v, want a pass with an empty, non-nil check list", result)
	}
}
