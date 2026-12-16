package gate

import (
	"context"
	"testing"

	"software-factory-components/internal/apm"
	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
)

var waiting = check.Outcome{Pending: true, Findings: []check.Finding{{Message: "waiting for a person"}}}

func TestApprovalsAreResolvedAfterJudges(t *testing.T) {
	c := &contract.Contract{
		Components: map[string]contract.Component{
			"sign":  {Type: contract.TypeApproval},
			"score": {Type: contract.TypeJudge},
			"lint":  {Type: contract.TypeValidator},
		},
		Extends: []contract.Extension{{Loop: "inner", Step: "verify", With: []string{"sign", "score", "lint"}, OnFail: contract.OnFailBlock}},
	}

	plan := Resolve(verify, []apm.Package{{Name: "demo", Contract: c}})

	var order []string
	for _, pc := range plan.Checks {
		order = append(order, pc.ID)
	}
	if got := order; len(got) != 3 || got[0] != "lint" || got[1] != "score" || got[2] != "sign" {
		t.Errorf("order = %v, want validator, judge, approval", got)
	}
}

func TestAGateWithAMissingApprovalIsPending(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": pass}}
	approvals := &fakeRunner{outcomes: map[string]check.Outcome{"a": waiting}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block"), planned("a", "approval", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Approval: approvals})

	if result.Status != StatusPending || result.Passed() {
		t.Errorf("status = %s, want pending and not passed", result.Status)
	}
	if got := statuses(result); got != "v=pass a=pending" {
		t.Errorf("statuses = %s", got)
	}
}

func TestAnApprovalIsNotAskedForAfterABlockingFailure(t *testing.T) {
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": fail}}
	approvals := &fakeRunner{outcomes: map[string]check.Outcome{"a": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("j", "judge", "block"), planned("a", "approval", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Judge: judges, Approval: approvals})

	if result.Status != StatusFail || approvals.ran() != "" {
		t.Errorf("status = %s, approvals ran %q; want fail and no approval asked", result.Status, approvals.ran())
	}
	if got := statuses(result); got != "j=fail a=skipped" {
		t.Errorf("statuses = %s", got)
	}
}

func TestAnApprovalIsStillAskedForAfterAFailureUnderWarn(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": fail}}
	approvals := &fakeRunner{outcomes: map[string]check.Outcome{"a": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "warn"), planned("a", "approval", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Approval: approvals})

	if result.Status != StatusPass || statuses(result) != "v=warn a=pass" {
		t.Errorf("status = %s, statuses = %s", result.Status, statuses(result))
	}
}

func TestARejectedApprovalFailsTheGate(t *testing.T) {
	approvals := &fakeRunner{outcomes: map[string]check.Outcome{"a": fail, "b": waiting}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("b", "approval", "block"), planned("a", "approval", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Approval: approvals})

	if result.Status != StatusFail {
		t.Errorf("status = %s, want fail: a rejection outweighs a missing approval", result.Status)
	}
}

func TestAMissingApprovalUnderWarnDoesNotHoldTheGate(t *testing.T) {
	approvals := &fakeRunner{outcomes: map[string]check.Outcome{"a": waiting}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("a", "approval", "warn")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Approval: approvals})

	if result.Status != StatusPass || statuses(result) != "a=warn" {
		t.Errorf("status = %s, statuses = %s; want pass with a warning", result.Status, statuses(result))
	}
}

func TestArtifactsExpandsPatternsLikeAGateDoes(t *testing.T) {
	got, err := Artifacts(workspaceWithSpecs(t), []string{"specs/*.md", "specs/a.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "specs/a.md" || got[1] != "specs/b.md" {
		t.Errorf("artifacts = %v, want both specs once, sorted", got)
	}
}
