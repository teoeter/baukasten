package contract

import (
	"strings"
	"testing"
)

const valid = `apiVersion: fgc/v1alpha1
kind: Contract
package: demo
components:
  writer:
    type: skill
  format:
    type: validator
    artifacts: ["specs/*.md"]
    run:
      exec: [sh, -c, "true"]
  wording:
    type: judge
    artifacts: ["specs/**/*.md"]
    judge:
      rubric: checks/wording/rubric.md
extends:
  - loop: inner
    step: verify
    with: [format]
  - loop: outer
    step: review
    with: [wording]
    on_fail: warn
  - loop: outer
    step: specify
    with: [writer]
`

func TestParseReadsAnExtensionWithoutChecks(t *testing.T) {
	c, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	ext := c.Extends[2]
	if strings.Join(ext.With, ",") != "writer" || c.Components["writer"].Type != TypeSkill {
		t.Errorf("with = %v of type %q, want the skill writer", ext.With, c.Components["writer"].Type)
	}
	if ext.OnFail != "" {
		t.Errorf("on_fail = %q, want none on an entry that names no check", ext.OnFail)
	}
}

func TestComponentIsCheckForValidatorsAndJudgesOnly(t *testing.T) {
	for typ, want := range map[string]bool{TypeSkill: false, TypeInstruction: false, TypeValidator: true, TypeJudge: true} {
		if got := (Component{Type: typ}).IsCheck(); got != want {
			t.Errorf("IsCheck of a %s = %v, want %v", typ, got, want)
		}
	}
}

func TestParseRejectsAFailurePolicyWithNoCheckToApplyItTo(t *testing.T) {
	for _, policy := range []string{"on_fail: warn", "on_empty: skip"} {
		src := strings.Replace(valid, "    with: [writer]\n", "    with: [writer]\n    "+policy+"\n", 1)

		_, err := Parse([]byte(src))

		key, _, _ := strings.Cut(policy, ":")
		if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "outer/specify") {
			t.Errorf("%s: Parse error = %v, want one naming %s and outer/specify", policy, err, key)
		}
	}
}

func TestParseAllowsAFailurePolicyWhenTheEntryMixesGuidanceAndChecks(t *testing.T) {
	src := strings.Replace(valid, "    with: [writer]\n", "    with: [writer, format]\n    on_fail: warn\n    on_empty: skip\n", 1)

	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if ext := c.Extends[2]; ext.OnFail != OnFailWarn || ext.OnEmpty != "skip" {
		t.Errorf("on_fail=%q on_empty=%q, want warn and skip", ext.OnFail, ext.OnEmpty)
	}
}

func TestParseAppliesDefaults(t *testing.T) {
	c, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := c.Extends[0].OnFail; got != OnFailBlock {
		t.Errorf("extends 1 on_fail = %q, want block", got)
	}
	if got := c.Extends[1].OnFail; got != OnFailWarn {
		t.Errorf("extends 2 on_fail = %q, want warn", got)
	}
	if got := c.Components["format"].Run.TimeoutSeconds; got != 60 {
		t.Errorf("default timeout = %d, want 60", got)
	}
	if got := c.Components["wording"].Judge.PassScore(); got != 0.8 {
		t.Errorf("default pass score = %v, want 0.8", got)
	}
}

func TestParseKeepsAnExplicitThresholdOfZero(t *testing.T) {
	src := strings.Replace(valid, "rubric: checks/wording/rubric.md", "rubric: checks/wording/rubric.md\n      threshold: 0", 1)

	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := c.Components["wording"].Judge.PassScore(); got != 0 {
		t.Errorf("pass score = %v, want 0", got)
	}
}

func TestParseRejectsAnExtensionThatNamesAnUndefinedComponent(t *testing.T) {
	src := strings.Replace(valid, "with: [format]", "with: [format, ghost]", 1)

	_, err := Parse([]byte(src))

	if err == nil || !strings.Contains(err.Error(), `"ghost"`) {
		t.Errorf("Parse error = %v, want one naming \"ghost\"", err)
	}
}

func TestParseRejectsAContractThatBreaksTheSpecification(t *testing.T) {
	src := strings.Replace(valid, "type: validator", "type: linter", 1)

	if _, err := Parse([]byte(src)); err == nil {
		t.Error("Parse = nil error for an unknown component type")
	}
}

func TestLoadTheSpecAsCodeContract(t *testing.T) {
	c, err := Load("../../packages/spec-as-code/contract.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if c.Package != "spec-as-code" || len(c.Components) != 5 || len(c.Extends) != 3 {
		t.Fatalf("package=%s components=%d extends=%d, want spec-as-code 5 3", c.Package, len(c.Components), len(c.Extends))
	}
	specify := c.Extends[0]
	if specify.Loop != "outer" || specify.Step != "specify" || strings.Join(specify.With, ",") != "spec-as-code,use-case-template,rule-references" {
		t.Errorf("first entry of extends = %+v, want outer/specify with the skill and the two validators", specify)
	}
	if c.Components["spec-as-code"].Type != TypeSkill {
		t.Errorf("spec-as-code is a %q, want a skill", c.Components["spec-as-code"].Type)
	}
	if got := c.Components["use-case-template"].Run.Exec; strings.Join(got, " ") != "go run ./checks/use-case-template" {
		t.Errorf("exec = %v", got)
	}
}

func TestParseRejectsComponentsWithFieldsOfAnotherType(t *testing.T) {
	cases := map[string][2]string{
		"a skill with artifacts":          {"  writer:\n    type: skill\n", "  writer:\n    type: skill\n    artifacts: [\"specs/*.md\"]\n"},
		"an instruction with a command":   {"  writer:\n    type: skill\n", "  writer:\n    type: instruction\n    run:\n      exec: [sh]\n"},
		"a validator without artifacts":   {"    artifacts: [\"specs/*.md\"]\n    run:", "    run:"},
		"a judge without artifacts":       {"    artifacts: [\"specs/**/*.md\"]\n", ""},
		"a validator with a rubric":       {"      exec: [sh, -c, \"true\"]\n", "      exec: [sh, -c, \"true\"]\n    judge:\n      rubric: r.md\n"},
		"an entry of extends with no ids": {"    with: [writer]\n", "    with: []\n"},
		"an entry that still says checks": {"    with: [format]\n", "    checks: [format]\n"},
	}
	for name, change := range cases {
		if !strings.Contains(valid, change[0]) {
			t.Fatalf("%s: fixture does not contain %q", name, change[0])
		}
		if _, err := Parse([]byte(strings.Replace(valid, change[0], change[1], 1))); err == nil {
			t.Errorf("Parse = nil error for %s", name)
		}
	}
}
