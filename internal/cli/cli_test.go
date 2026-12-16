package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/check"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/step"
)

const factoryYAML = `apiVersion: fgc/v1alpha1
kind: Factory
name: demo
entry: outer
loops:
  outer:
    steps:
      - id: specify
      - id: build
        loop: inner
      - id: review
  inner:
    steps:
      - id: implement
      - id: verify
`

// The validator replies with whatever verdict.json in its package holds, so a
// test controls it by writing that file.
const contractYAML = `apiVersion: fgc/v1alpha1
kind: Contract
package: demo
components:
  writer:
    type: skill
  house-style:
    type: instruction
  format:
    type: validator
    artifacts: ["specs/*.md"]
    run:
      exec: [sh, -c, "cat >/dev/null; cat verdict.json"]
  wording:
    type: judge
    artifacts: ["specs/*.md"]
    judge:
      rubric: rubric.md
extends:
  - loop: inner
    step: verify
    with: [format]
  - loop: outer
    step: review
    with: [wording]
  - loop: outer
    step: specify
    with: [writer, house-style]
`

const (
	passing = `{"pass":true,"findings":[]}`
	failing = `{"pass":false,"findings":[{"artifact":"specs/a.md","line":2,"rule":"missing-section","message":"Section missing."}]}`
)

type fakeJudge struct{ score float64 }

func (f fakeJudge) Evaluate(context.Context, check.JudgeRequest) (check.JudgeVerdict, error) {
	return check.JudgeVerdict{Score: f.score}, nil
}

func workspace(t *testing.T, validatorVerdict string) string {
	t.Helper()
	ws := t.TempDir()
	files := map[string]string{
		"factory.yaml":                                                          factoryYAML,
		"apm.lock.yaml":                                                         "lockfile_version: '1'\ndependencies:\n- repo_url: _local/demo\n  source: local\n",
		"apm_modules/_local/demo/apm.yml":                                       "name: demo\nversion: 0.1.0\n",
		"apm_modules/_local/demo/contract.yaml":                                 contractYAML,
		"apm_modules/_local/demo/rubric.md":                                     "# Rubric\n",
		"apm_modules/_local/demo/verdict.json":                                  validatorVerdict,
		"apm_modules/_local/demo/.apm/skills/writer/SKILL.md":                   "---\nname: writer\n---\nWrite one use case per file.\n",
		"apm_modules/_local/demo/.apm/instructions/house-style.instructions.md": "Write plainly.\n",
		"specs/a.md": "# A\n",
	}
	for name, content := range files {
		path := filepath.Join(ws, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func run(ws string, judge check.Judge, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	app := App{Stdout: &out, Stderr: &errOut, Judge: judge}
	code = app.Run(append(args, "--workspace", ws))
	return code, out.String(), errOut.String()
}

func TestValidateAcceptsAValidWorkspace(t *testing.T) {
	code, stdout, stderr := run(workspace(t, passing), nil, "validate")

	if code != 0 || !strings.Contains(stdout, "1 contract(s) are valid") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestValidateWarnsAboutExtensionsOfStepsTheFactoryLacks(t *testing.T) {
	ws := workspace(t, passing)
	contract := strings.Replace(contractYAML, "step: review", "step: audit", 1)
	if err := os.WriteFile(filepath.Join(ws, "apm_modules/_local/demo/contract.yaml"), []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := run(ws, nil, "validate")

	if code != 0 || !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "outer/audit") {
		t.Errorf("code=%d stderr=%q, want exit 0 with a warning naming outer/audit", code, stderr)
	}
}

func TestValidateFailsWithoutALockfile(t *testing.T) {
	ws := workspace(t, passing)
	if err := os.Remove(filepath.Join(ws, "apm.lock.yaml")); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := run(ws, nil, "validate")

	if code != 2 || !strings.Contains(stderr, "apm install") {
		t.Errorf("code=%d stderr=%q, want exit 2 telling the user to run apm install", code, stderr)
	}
}

func TestPlanListsEveryStepInWalkOrderWithWhatItLoadsAndChecks(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "plan")

	if code != 0 {
		t.Fatalf("code = %d\n%s", code, stdout)
	}
	want := []string{
		"outer/specify\n  loads instruction demo/house-style\n  loads skill demo/writer\n  no checks attached",
		"inner/implement\n  no checks attached",
		"inner/verify\n  1. demo/format  validator  block  sh -c cat >/dev/null; cat verdict.json",
		"outer/review\n  1. demo/wording  judge  block  rubric rubric.md",
	}
	at := 0
	for _, fragment := range want {
		i := strings.Index(stdout[at:], fragment)
		if i < 0 {
			t.Fatalf("plan output lacks %q after offset %d:\n%s", fragment, at, stdout)
		}
		at += i
	}
}

func TestGateExitsZeroWhenItPasses(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "gate", "--loop", "inner", "--step", "verify")

	if code != 0 || !strings.Contains(stdout, "gate inner/verify: PASS") {
		t.Errorf("code=%d stdout=%q", code, stdout)
	}
}

func TestGateExitsOneAndPrintsFindingsWhenItFails(t *testing.T) {
	code, stdout, _ := run(workspace(t, failing), nil, "gate", "--loop", "inner", "--step", "verify")

	if code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	for _, fragment := range []string{"gate inner/verify: FAIL", "demo/format", "specs/a.md:2 [missing-section] Section missing."} {
		if !strings.Contains(stdout, fragment) {
			t.Errorf("output lacks %q:\n%s", fragment, stdout)
		}
	}
}

func TestGateRunsJudgesThroughTheConfiguredBackend(t *testing.T) {
	ws := workspace(t, passing)

	code, stdout, _ := run(ws, fakeJudge{score: 0.9}, "gate", "--loop", "outer", "--step", "review")
	if code != 0 || !strings.Contains(stdout, "score 0.90") {
		t.Errorf("passing judge: code=%d stdout=%q", code, stdout)
	}

	code, _, _ = run(ws, fakeJudge{score: 0.5}, "gate", "--loop", "outer", "--step", "review")
	if code != 1 {
		t.Errorf("failing judge: code = %d, want 1", code)
	}
}

func TestGateRejectsAnAddressTheFactoryLacks(t *testing.T) {
	code, _, stderr := run(workspace(t, passing), nil, "gate", "--loop", "inner", "--step", "nowhere")

	if code != 2 || !strings.Contains(stderr, "inner/nowhere") {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
}

func TestGateJSONIsAGateResult(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "gate", "--loop", "inner", "--step", "verify", "--json")

	var result gate.Result
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("output is not a gate result: %v\n%s", err, stdout)
	}
	if code != 0 || !result.Passed() || len(result.Checks) != 1 || result.Checks[0].Check != "format" {
		t.Errorf("code=%d result=%+v", code, result)
	}
}

func TestRunWalksEveryGateWhenAllPass(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), fakeJudge{score: 1}, "run")

	if code != 0 || !strings.Contains(stdout, "gate outer/review: PASS") || strings.Count(stdout, "gate ") != 5 {
		t.Errorf("code=%d, want 0 and five gate reports:\n%s", code, stdout)
	}
}

func TestRunStopsAfterTheFirstFailedGate(t *testing.T) {
	code, stdout, _ := run(workspace(t, failing), fakeJudge{score: 1}, "run")

	if code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	if !strings.Contains(stdout, "gate inner/verify: FAIL") || strings.Contains(stdout, "outer/review") {
		t.Errorf("run did not stop at inner/verify:\n%s", stdout)
	}
}

func rewriteContract(t *testing.T, ws, old, new string) {
	t.Helper()
	if !strings.Contains(contractYAML, old) {
		t.Fatalf("contract fixture does not contain %q", old)
	}
	path := filepath.Join(ws, "apm_modules/_local/demo/contract.yaml")
	if err := os.WriteFile(path, []byte(strings.Replace(contractYAML, old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestValidateWarnsAboutGuidanceForAStepThatRunsALoop(t *testing.T) {
	ws := workspace(t, passing)
	rewriteContract(t, ws, "step: specify", "step: build")

	code, _, stderr := run(ws, nil, "validate")

	if code != 0 || !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "outer/build") {
		t.Errorf("code=%d stderr=%q, want exit 0 with a warning naming outer/build", code, stderr)
	}
}

func TestValidateFailsWhenADeclaredSkillIsNotShipped(t *testing.T) {
	ws := workspace(t, passing)
	rewriteContract(t, ws, "  writer:\n    type: skill\n", "  writer:\n    type: skill\n  ghost:\n    type: skill\n")

	code, _, stderr := run(ws, nil, "validate")

	if code != 2 || !strings.Contains(stderr, `"ghost" is a skill`) {
		t.Errorf("code=%d stderr=%q, want exit 2 naming the skill \"ghost\"", code, stderr)
	}
}

func TestPlanJSONListsWhatEachStepLoadsWithoutContent(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "plan", "--json")

	var steps []struct {
		Loop, Step   string
		Instructions []map[string]string
		Skills       []map[string]string
		Checks       []map[string]string
	}
	if err := json.Unmarshal([]byte(stdout), &steps); err != nil {
		t.Fatalf("output is not a list of steps: %v\n%s", err, stdout)
	}
	if code != 0 || len(steps) != 5 || steps[0].Step != "specify" {
		t.Fatalf("code=%d steps=%+v, want five steps starting at specify", code, steps)
	}
	specify := steps[0]
	if len(specify.Instructions) != 1 || len(specify.Skills) != 1 || specify.Skills[0]["name"] != "writer" || len(specify.Checks) != 0 {
		t.Errorf("specify = %+v", specify)
	}
	if _, has := specify.Skills[0]["content"]; has {
		t.Error("plan carries the skill's content; only the step brief should")
	}
}

func TestStepPrintsInstructionsThenSkillsWithTheirContent(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "step", "--loop", "outer", "--step", "specify")

	if code != 0 {
		t.Fatalf("code = %d\n%s", code, stdout)
	}
	want := []string{
		"step outer/specify",
		"instruction demo/house-style",
		"Write plainly.",
		"skill demo/writer",
		"apm_modules/_local/demo/.apm/skills/writer",
		"Write one use case per file.",
	}
	at := 0
	for _, fragment := range want {
		i := strings.Index(stdout[at:], fragment)
		if i < 0 {
			t.Fatalf("brief lacks %q after offset %d:\n%s", fragment, at, stdout)
		}
		at += i
	}
}

func TestStepJSONIsABrief(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "step", "--loop", "outer", "--step", "specify", "--json")

	var brief step.Brief
	if err := json.Unmarshal([]byte(stdout), &brief); err != nil {
		t.Fatalf("output is not a brief: %v\n%s", err, stdout)
	}
	if code != 0 || brief.Loop != "outer" || brief.Step != "specify" || len(brief.Instructions) != 1 || len(brief.Skills) != 1 {
		t.Fatalf("code=%d brief=%+v", code, brief)
	}
	skill := brief.Skills[0]
	if skill.Package != "demo" || skill.Name != "writer" || skill.Path != "apm_modules/_local/demo/.apm/skills/writer" || !strings.Contains(skill.Content, "Write one use case per file.") {
		t.Errorf("skill = %+v", skill)
	}
}

func TestStepExitsZeroWhenTheStepLoadsNothing(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "step", "--loop", "inner", "--step", "verify")

	if code != 0 || !strings.Contains(stdout, "step inner/verify: no skills or instructions") {
		t.Errorf("code=%d stdout=%q", code, stdout)
	}
}

func TestStepRejectsAnAddressTheFactoryLacks(t *testing.T) {
	code, _, stderr := run(workspace(t, passing), nil, "step", "--loop", "outer", "--step", "nowhere")

	if code != 2 || !strings.Contains(stderr, "outer/nowhere") {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
}

func TestFactoryFlagAcceptsAnAbsolutePath(t *testing.T) {
	ws := workspace(t, passing)
	elsewhere := filepath.Join(t.TempDir(), "other.yaml")
	if err := os.Rename(filepath.Join(ws, "factory.yaml"), elsewhere); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := run(ws, nil, "validate", "--factory", elsewhere)

	if code != 0 {
		t.Errorf("code=%d stderr=%q, want the factory read from its absolute path", code, stderr)
	}
}
