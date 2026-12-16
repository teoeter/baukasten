package prompt

import (
	"strings"
	"testing"

	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/step"
)

func input() Input {
	addr := factory.Address{Loop: "outer", Step: "specify"}
	return Input{
		Addr:        addr,
		Description: "Write the specification of the change.",
		Request:     "Customers can cancel an order.",
		Brief: &step.Brief{
			Instructions: []step.Entry{{Package: "house", Name: "tone", Path: "apm_modules/house/.apm/instructions/tone.instructions.md", Content: "Write plainly.\n"}},
			Skills:       []step.Entry{{Package: "spec-as-code", Name: "spec-as-code", Path: "apm_modules/_local/spec-as-code/.apm/skills/spec-as-code", Content: "One use case per file.\n"}},
		},
		Plan: gate.Plan{Address: addr, Checks: []gate.PlannedCheck{
			{Spec: check.Spec{Package: "spec-as-code", ID: "use-case-template", Check: contract.Component{
				Type: contract.TypeValidator, Description: "Every use case follows the template.", Artifacts: []string{"specs/use-cases/*.md"}}}},
			{Spec: check.Spec{Package: "sign-off", ID: "release", Check: contract.Component{
				Type: contract.TypeApproval, Artifacts: []string{"specs/**/*.md", "app/**/*.go"}}}},
		}},
		Protected:   []string{"apm_modules/", "factory.yaml"},
		Tools:       []string{"Read", "Edit", "Bash(go *)"},
		Attempt:     1,
		MaxAttempts: 3,
	}
}

func contains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestSystemNamesTheStepTheRulesTheGateAndTheGuidance(t *testing.T) {
	got := System(input())

	contains(t, got,
		"step outer/specify",
		"`apm_modules/`", "`factory.yaml`",
		"You have these tools and no others: `Read`, `Edit`, `Bash(go *)`.",
		"`spec-as-code/use-case-template` (validator, deterministic): Every use case follows the template. Reads `specs/use-cases/*.md`.",
		"`sign-off/release` (approval, given by a person) Reads `specs/**/*.md`, `app/**/*.go`.",
		"### Instruction `house/tone`\n\nWrite plainly.",
		"### Skill `spec-as-code/spec-as-code`",
		"`apm_modules/_local/spec-as-code/.apm/skills/spec-as-code`",
		"One use case per file.",
		"the step report",
	)
	if strings.Index(got, "### Instruction") > strings.Index(got, "### Skill") {
		t.Error("skills come before instructions, want instructions first")
	}
}

func TestSystemSaysSoWhenTheGateHasNoChecks(t *testing.T) {
	in := input()
	in.Plan.Checks = nil

	contains(t, System(in), "No checks are attached to the gate of this step.")
}

func TestSystemIsTheSameForEveryAttempt(t *testing.T) {
	first, retry := input(), input()
	retry.Attempt, retry.Findings = 2, "gate outer/specify: FAIL"

	if System(first) != System(retry) {
		t.Error("the system prompt changed between attempts")
	}
}

func TestTaskHoldsTheRequestTheStepAndTheAttempt(t *testing.T) {
	got := Task(input())

	contains(t, got,
		"# Change request\n\nCustomers can cancel an order.",
		"`outer/specify`: Write the specification of the change.",
		"This is attempt 1 of 3.",
	)
	for _, absent := range []string{"Reports of earlier steps", "Findings"} {
		if strings.Contains(got, absent) {
			t.Errorf("a first attempt at the first step mentions %q:\n%s", absent, got)
		}
	}
}

func TestTaskCarriesReportsFindingsAndRework(t *testing.T) {
	in := input()
	in.Attempt = 2
	in.Reports = []Report{{Step: "outer/plan", Text: "Wrote plans/PLAN-001.md."}}
	in.Findings = "gate outer/specify: FAIL\n  fail spec-as-code/use-case-template"
	in.Rework = "gate outer/build: FAIL\n  fail go-tdd/go-test"

	got := Task(in)

	contains(t, got,
		"## outer/plan\n\nWrote plans/PLAN-001.md.",
		"# Findings to repair",
		"fail spec-as-code/use-case-template",
		"# Findings that sent this loop back to work",
		"fail go-tdd/go-test",
		"This is attempt 2 of 3.",
	)
}

func TestALongReportIsCut(t *testing.T) {
	in := input()
	in.Reports = []Report{{Step: "outer/plan", Text: strings.Repeat("x", maxReport+500)}}

	got := Task(in)

	if strings.Contains(got, strings.Repeat("x", maxReport+1)) || !strings.Contains(got, "[report cut here]") {
		t.Error("a report longer than the limit was passed on whole")
	}
}
