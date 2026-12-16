package gate

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
)

// Gate verdicts. A pending gate has not failed, but waits for a person to
// give an approval before it lets the step through.
const (
	StatusPass    = "pass"
	StatusFail    = "fail"
	StatusPending = "pending"
)

// Runners supplies the runner for each check type.
type Runners struct {
	Validator check.Runner
	Judge     check.Runner
	Approval  check.Runner
}

// CheckResult is the outcome of one check at a gate.
type CheckResult struct {
	Package  string          `json:"package"`
	Check    string          `json:"check"`
	Type     string          `json:"type"`
	OnFail   string          `json:"on_fail"`
	Status   check.Status    `json:"status"`
	Score    *float64        `json:"score,omitempty"`
	Findings []check.Finding `json:"findings"`
	Error    string          `json:"error,omitempty"`
}

// Result is the verdict of one gate.
type Result struct {
	Loop   string        `json:"loop"`
	Step   string        `json:"step"`
	Status string        `json:"status"`
	Checks []CheckResult `json:"checks"`
}

// Passed reports whether the gate let the step through.
func (r Result) Passed() bool { return r.Status == StatusPass }

// Run executes plan and computes the gate verdict.
//
// Every validator runs. Judges run only if no validator under on_fail: block
// failed or errored. Approvals are asked for only if no check under on_fail:
// block failed or errored, so a person never signs off work the machines
// reject. The gate fails if any check under on_fail: block failed or errored;
// failures under on_fail: warn are reported only. A gate that did not fail is
// pending while an approval under on_fail: block is missing.
func Run(ctx context.Context, workspace string, plan Plan, runners Runners) Result {
	result := Result{Loop: plan.Address.Loop, Step: plan.Address.Step, Status: StatusPass, Checks: []CheckResult{}}
	validatorBlocked := false // a blocking validator failed
	blocked := false          // any blocking check failed
	pending := false          // a blocking approval is missing

	for _, pc := range plan.Checks {
		kind := pc.Check.Type
		cr := CheckResult{Package: pc.Package, Check: pc.ID, Type: kind, OnFail: pc.OnFail, Findings: []check.Finding{}}

		if (kind == contract.TypeJudge && validatorBlocked) || (kind == contract.TypeApproval && blocked) {
			cr.Status = check.StatusSkipped
			result.Checks = append(result.Checks, cr)
			continue
		}

		runner := runners.Validator
		switch kind {
		case contract.TypeJudge:
			runner = runners.Judge
		case contract.TypeApproval:
			runner = runners.Approval
		}
		outcome := runOne(ctx, workspace, plan, pc, runner)

		cr.Score = outcome.Score
		if outcome.Findings != nil {
			cr.Findings = outcome.Findings
		}
		switch {
		case outcome.Err != nil:
			cr.Status = check.StatusError
			cr.Error = outcome.Err.Error()
		case outcome.Pending:
			cr.Status = check.StatusPending
		case outcome.Passed:
			cr.Status = check.StatusPass
		default:
			cr.Status = check.StatusFail
		}

		if cr.Status != check.StatusPass {
			switch {
			case pc.OnFail != contract.OnFailBlock:
				if cr.Status != check.StatusError {
					cr.Status = check.StatusWarn
				}
			case cr.Status == check.StatusPending:
				pending = true
			default:
				result.Status = StatusFail
				blocked = true
				validatorBlocked = validatorBlocked || kind == contract.TypeValidator
			}
		}
		result.Checks = append(result.Checks, cr)
	}
	if result.Status == StatusPass && pending {
		result.Status = StatusPending
	}
	return result
}

// runOne expands the check's artifact patterns and hands the files to runner.
// A check with nothing to read fails closed without running.
func runOne(ctx context.Context, workspace string, plan Plan, pc PlannedCheck, runner check.Runner) check.Outcome {
	artifacts, err := expand(workspace, pc.Check.Artifacts)
	if err != nil {
		return check.Outcome{Err: err}
	}
	if len(artifacts) == 0 {
		return check.Outcome{Findings: []check.Finding{{
			Message: "no artifacts matched: " + strings.Join(pc.Check.Artifacts, ", "),
		}}}
	}
	if runner == nil {
		return check.Outcome{Err: fmt.Errorf("no runner configured for %s checks", pc.Check.Type)}
	}
	return runner.Run(ctx, check.Request{
		Workspace: workspace,
		Loop:      plan.Address.Loop,
		Step:      plan.Address.Step,
		Spec:      pc.Spec,
		Artifacts: artifacts,
	})
}

// expand returns the files under workspace that match any pattern, sorted and
// without duplicates, as slash-separated paths relative to workspace.
func expand(workspace string, patterns []string) ([]string, error) {
	fsys := os.DirFS(workspace)
	seen := map[string]bool{}
	var files []string
	for _, pattern := range patterns {
		matches, err := doublestar.Glob(fsys, pattern, doublestar.WithFilesOnly())
		if err != nil {
			return nil, fmt.Errorf("artifact pattern %q is not valid: %w", pattern, err)
		}
		for _, m := range matches {
			if !seen[m] {
				seen[m] = true
				files = append(files, m)
			}
		}
	}
	slices.Sort(files)
	return files, nil
}
