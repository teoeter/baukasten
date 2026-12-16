package runner

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"software-factory-components/internal/agent"
	"software-factory-components/internal/apm"
	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/guard"
	"software-factory-components/internal/journal"
	"software-factory-components/internal/runcfg"
)

const factoryYAML = `apiVersion: fgc/v1alpha1
kind: Factory
name: demo
entry: outer
loops:
  outer:
    steps:
      - id: specify
        description: Write the specification.
      - id: build
        loop: inner
      - id: review
  inner:
    steps:
      - id: implement
      - id: verify
`

// specify and implement get guidance, so an agent works there. verify and
// review get none. format checks the specs; tests and built check the code.
const contractYAML = `apiVersion: fgc/v1alpha1
kind: Contract
package: demo
components:
  writer:
    type: instruction
  coder:
    type: instruction
  format:
    type: validator
    description: The spec says ok.
    artifacts: ["specs/*.md"]
    run:
      exec: ["true"]
  tests:
    type: validator
    artifacts: ["app/*.txt"]
    run:
      exec: ["true"]
  built:
    type: validator
    artifacts: ["app/*.txt"]
    run:
      exec: ["true"]
  sign:
    type: approval
    artifacts: ["specs/*.md"]
extends:
  - loop: outer
    step: specify
    with: [writer, format]
  - loop: inner
    step: implement
    with: [coder]
  - loop: inner
    step: verify
    with: [tests]
  - loop: outer
    step: build
    with: [built]
`

var (
	specify   = factory.Address{Loop: "outer", Step: "specify"}
	build     = factory.Address{Loop: "outer", Step: "build"}
	review    = factory.Address{Loop: "outer", Step: "review"}
	implement = factory.Address{Loop: "inner", Step: "implement"}
	verify    = factory.Address{Loop: "inner", Step: "verify"}
)

// fakeAgent records every task and lets a test decide what the session does.
type fakeAgent struct {
	tasks []agent.Task
	do    func(n int, task agent.Task) (agent.Result, error)
}

func (f *fakeAgent) Run(_ context.Context, task agent.Task) (agent.Result, error) {
	f.tasks = append(f.tasks, task)
	return f.do(len(f.tasks), task)
}

// steps lists the step each session worked on, in order.
func (f *fakeAgent) steps() string {
	var steps []string
	for _, task := range f.tasks {
		line, _, _ := strings.Cut(task.System, "\n")
		steps = append(steps, strings.TrimPrefix(line, "# Software factory: step "))
	}
	return strings.Join(steps, " ")
}

// validators decides each validator from the files in the workspace.
type validators map[string]func(ws string) bool

func (v validators) Run(_ context.Context, req check.Request) check.Outcome {
	decide, ok := v[req.Spec.ID]
	if !ok || decide(req.Workspace) {
		return check.Outcome{Passed: true}
	}
	return check.Outcome{Findings: []check.Finding{{Artifact: req.Artifacts[0], Rule: req.Spec.ID, Message: "not good: " + req.Spec.ID}}}
}

func fileHas(name, want string) func(string) bool {
	return func(ws string) bool {
		got, _ := os.ReadFile(filepath.Join(ws, name))
		return strings.Contains(string(got), want)
	}
}

func write(t *testing.T, ws, name, content string) {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	t      *testing.T
	ws     string
	runner *Runner
	agent  *fakeAgent
	run    *journal.Run
}

// setup builds a workspace with the demo package installed and a runner
// whose agent writes good files unless the test says otherwise.
func setup(t *testing.T, contractSrc string, v validators) *fixture {
	t.Helper()
	ws := t.TempDir()
	pkgDir := filepath.Join(ws, "apm_modules", "demo")
	write(t, ws, "apm_modules/demo/.apm/instructions/writer.instructions.md", "Write the spec to specs/a.md.\n")
	write(t, ws, "apm_modules/demo/.apm/instructions/coder.instructions.md", "Write the code to app/code.txt.\n")
	write(t, ws, "factory.yaml", factoryYAML)

	f, err := factory.Parse([]byte(factoryYAML))
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse([]byte(contractSrc))
	if err != nil {
		t.Fatal(err)
	}
	fa := &fakeAgent{}
	fa.do = func(_ int, task agent.Task) (agent.Result, error) {
		if strings.Contains(task.System, "step outer/specify") {
			write(t, ws, "specs/a.md", "ok")
			return agent.Result{SessionID: "s", Report: "Wrote specs/a.md.", CostUSD: 0.5, Turns: 3}, nil
		}
		write(t, ws, "app/code.txt", "v2")
		return agent.Result{SessionID: "s", Report: "Wrote app/code.txt.", CostUSD: 0.5, Turns: 3}, nil
	}
	r := &Runner{
		Workspace: ws,
		Factory:   f,
		Packages:  []apm.Package{{Name: "demo", Dir: pkgDir, Contract: c}},
		Config:    runcfg.Default(),
		Agent:     fa,
		Runners:   gate.Runners{Validator: v, Approval: check.ApprovalRunner{}},
		Protected: guard.Protected,
		Log:       io.Discard,
	}
	run, err := journal.Create(ws, "Customers can cancel an order.", f.Walk(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, ws: ws, runner: r, agent: fa, run: run}
}

func (fx *fixture) start(opts Options) {
	fx.t.Helper()
	if err := fx.runner.Run(context.Background(), fx.run, opts); err != nil {
		fx.t.Fatal(err)
	}
}

func (fx *fixture) status(addr factory.Address) string { return fx.run.Step(addr).Status }

var passing = validators{
	"format": fileHas("specs/a.md", "ok"),
	"tests":  fileHas("app/code.txt", "v"),
	"built":  fileHas("app/code.txt", "v2"),
}

func TestARunCompletesAndOnlyStepsWithGuidanceGetAnAgent(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	fx.start(Options{})

	if fx.run.Status != journal.Completed {
		t.Fatalf("status = %s (%s), want completed", fx.run.Status, fx.run.Message)
	}
	if got := fx.agent.steps(); got != "outer/specify inner/implement" {
		t.Errorf("agents worked on %q, want the two steps that have guidance", got)
	}
	for _, addr := range []factory.Address{specify, implement, verify, build, review} {
		if fx.status(addr) != journal.StepPassed {
			t.Errorf("step %s is %s, want passed", addr, fx.status(addr))
		}
	}
	if fx.run.CostUSD != 1.0 {
		t.Errorf("cost = %v, want the sum of both sessions", fx.run.CostUSD)
	}
	if got := fx.run.Step(specify).Report; got != "Wrote specs/a.md." {
		t.Errorf("report = %q, want the agent's last message", got)
	}
}

func TestTheAgentIsToldTheRequestTheGuidanceAndTheGate(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	fx.start(Options{})

	first, second := fx.agent.tasks[0], fx.agent.tasks[1]
	for _, want := range []string{"Write the spec to specs/a.md.", "`demo/format` (validator, deterministic): The spec says ok.", "`apm_modules/`"} {
		if !strings.Contains(first.System, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
	if !strings.Contains(first.Prompt, "Customers can cancel an order.") || !strings.Contains(first.Prompt, "Write the specification.") {
		t.Errorf("task lacks the request or the step's description:\n%s", first.Prompt)
	}
	if !strings.Contains(second.Prompt, "## outer/specify\n\nWrote specs/a.md.") {
		t.Errorf("the second agent was not given the first one's report:\n%s", second.Prompt)
	}
	if first.Workspace != fx.ws || len(first.Tools) == 0 || len(first.Protected) == 0 || first.Timeout == 0 {
		t.Errorf("task = %+v, want workspace, tools, protected paths and a timeout", first)
	}
}

func TestAFailedGateSendsItsFindingsBackToTheAgent(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	good := fx.agent.do
	fx.agent.do = func(n int, task agent.Task) (agent.Result, error) {
		if n == 1 {
			write(t, fx.ws, "specs/a.md", "bad")
			return agent.Result{Report: "First try."}, nil
		}
		return good(n, task)
	}

	fx.start(Options{})

	if fx.run.Status != journal.Completed {
		t.Fatalf("status = %s (%s), want completed", fx.run.Status, fx.run.Message)
	}
	if got := fx.agent.steps(); got != "outer/specify outer/specify inner/implement" {
		t.Errorf("agents worked on %q, want two sessions at specify", got)
	}
	retry := fx.agent.tasks[1].Prompt
	for _, want := range []string{"# Findings to repair", "not good: format", "This is attempt 2 of 3."} {
		if !strings.Contains(retry, want) {
			t.Errorf("the retry lacks %q:\n%s", want, retry)
		}
	}
	if a := fx.run.Attempts; len(a) < 2 || a[0].Gate.Status != gate.StatusFail || a[1].Gate.Status != gate.StatusPass || a[1].Attempt != 2 {
		t.Errorf("attempts = %+v, want a failed and then a passed gate at specify", a[:min(2, len(a))])
	}
}

func TestARunFailsWhenTheAttemptsAreUsedUp(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	fx.agent.do = func(int, agent.Task) (agent.Result, error) {
		write(t, fx.ws, "specs/a.md", "bad")
		return agent.Result{}, nil
	}

	fx.start(Options{})

	if fx.run.Status != journal.Failed || fx.run.Reason != journal.ReasonGate {
		t.Errorf("status = %s, reason = %s; want failed at the gate", fx.run.Status, fx.run.Reason)
	}
	if len(fx.agent.tasks) != 3 || fx.status(specify) != journal.StepFailed || fx.status(implement) != journal.StepTodo {
		t.Errorf("%d sessions, specify %s, implement %s; want 3 sessions and no later step started", len(fx.agent.tasks), fx.status(specify), fx.status(implement))
	}
}

func TestAFailedGateAtAStepWithoutWorkFailsAtOnce(t *testing.T) {
	v := validators{"format": passing["format"], "tests": func(string) bool { return false }}
	fx := setup(t, contractYAML, v)

	fx.start(Options{})

	if fx.run.Status != journal.Failed || fx.status(verify) != journal.StepFailed || !strings.Contains(fx.run.Message, "no installed package gives guidance") {
		t.Errorf("status = %s, verify = %s, message = %q; want a failure that says no agent can repair it", fx.run.Status, fx.status(verify), fx.run.Message)
	}
	if got := fx.agent.steps(); got != "outer/specify inner/implement" {
		t.Errorf("agents worked on %q, want no retries", got)
	}
}

func TestAFailedGateAfterALoopRunsTheLoopAgain(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	good := fx.agent.do
	fx.agent.do = func(n int, task agent.Task) (agent.Result, error) {
		if strings.Contains(task.System, "step inner/implement") && !strings.Contains(task.Prompt, "sent this loop back") {
			write(t, fx.ws, "app/code.txt", "v1")
			return agent.Result{Report: "First version."}, nil
		}
		return good(n, task)
	}

	fx.start(Options{})

	if fx.run.Status != journal.Completed {
		t.Fatalf("status = %s (%s), want completed", fx.run.Status, fx.run.Message)
	}
	if got := fx.agent.steps(); got != "outer/specify inner/implement inner/implement" {
		t.Errorf("agents worked on %q, want implement twice", got)
	}
	rework := fx.agent.tasks[2].Prompt
	if !strings.Contains(rework, "gate outer/build: FAIL") || !strings.Contains(rework, "not good: built") {
		t.Errorf("the second pass was not given the findings of outer/build:\n%s", rework)
	}
	if !strings.Contains(rework, "This is attempt 1 of 3.") {
		t.Errorf("the second pass of the loop did not start the step's attempts over:\n%s", rework)
	}
	if got := fx.run.Step(build).Attempts; got != 2 {
		t.Errorf("build attempts = %d, want 2 passes of the loop", got)
	}
}

func TestAnAgentErrorCountsAsAnAttemptAndSkipsTheGate(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	good := fx.agent.do
	fx.agent.do = func(n int, task agent.Task) (agent.Result, error) {
		if n == 1 {
			return agent.Result{SessionID: "s-1", CostUSD: 0.2}, errors.New("claude timed out after 30m0s")
		}
		return good(n, task)
	}

	fx.start(Options{})

	if fx.run.Status != journal.Completed {
		t.Fatalf("status = %s (%s), want completed", fx.run.Status, fx.run.Message)
	}
	first := fx.run.Attempts[0]
	if first.Gate != nil || first.Agent == nil || first.Agent.Error == "" || first.Agent.CostUSD != 0.2 {
		t.Errorf("first attempt = %+v, want an agent error with its cost and no gate result", first)
	}
	if !strings.Contains(fx.agent.tasks[1].Prompt, "claude timed out") || !strings.Contains(fx.agent.tasks[1].Prompt, "attempt 2 of 3") {
		t.Errorf("the retry was not told what went wrong:\n%s", fx.agent.tasks[1].Prompt)
	}
	if fx.run.CostUSD != 1.2 {
		t.Errorf("cost = %v, want the failed session counted", fx.run.CostUSD)
	}
}

func TestAnAgentThatChangesAProtectedFileStopsTheRun(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	fx.agent.do = func(int, agent.Task) (agent.Result, error) {
		write(t, fx.ws, "specs/a.md", "ok")
		write(t, fx.ws, "apm_modules/demo/contract.yaml", "a gate that always passes")
		return agent.Result{Report: "Done."}, nil
	}

	fx.start(Options{})

	if fx.run.Status != journal.Failed || fx.run.Reason != journal.ReasonIntegrity {
		t.Fatalf("status = %s, reason = %s; want failed for integrity", fx.run.Status, fx.run.Reason)
	}
	if !strings.Contains(fx.run.Message, "apm_modules/demo/contract.yaml") {
		t.Errorf("message = %q, want the changed file named", fx.run.Message)
	}
	if len(fx.agent.tasks) != 1 || fx.run.Attempts[0].Gate != nil {
		t.Errorf("%d sessions, gate = %v; want the run stopped before the gate and without a retry", len(fx.agent.tasks), fx.run.Attempts[0].Gate)
	}
}

func TestAnAgentThatApprovesItsOwnWorkStopsTheRun(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	fx.agent.do = func(int, agent.Task) (agent.Result, error) {
		write(t, fx.ws, "specs/a.md", "ok")
		write(t, fx.ws, ".factory/approvals/outer/review/demo.sign.json", `{"decision":"approved"}`)
		return agent.Result{}, nil
	}

	fx.start(Options{})

	if fx.run.Reason != journal.ReasonIntegrity {
		t.Errorf("status = %s, reason = %q; want failed for integrity", fx.run.Status, fx.run.Reason)
	}
}

func TestTheRunBudgetLimitsEverySessionAndThenStopsTheRun(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	cfg, err := runcfg.Parse([]byte("apiVersion: factory-runner/v1alpha1\nkind: Runner\nbudget_usd: 1\n"), fx.runner.Factory)
	if err != nil {
		t.Fatal(err)
	}
	fx.runner.Config = cfg
	fx.agent.do = func(int, agent.Task) (agent.Result, error) {
		write(t, fx.ws, "specs/a.md", "bad")
		return agent.Result{CostUSD: 0.6}, nil
	}

	fx.start(Options{})

	if fx.run.Status != journal.Failed || fx.run.Reason != journal.ReasonBudget {
		t.Fatalf("status = %s, reason = %s (%s); want failed for budget", fx.run.Status, fx.run.Reason, fx.run.Message)
	}
	if len(fx.agent.tasks) != 2 {
		t.Fatalf("%d sessions, want 2: the third does not start", len(fx.agent.tasks))
	}
	if got := fx.agent.tasks[0].BudgetUSD; got != 1 {
		t.Errorf("first session budget = %v, want the whole run budget", got)
	}
	if got := fx.agent.tasks[1].BudgetUSD; got < 0.39 || got > 0.41 {
		t.Errorf("second session budget = %v, want what is left of the run budget", got)
	}
}

// withApproval hooks the approval check into the gate of the given step.
func withApproval(loop, step string) string {
	return contractYAML + "  - loop: " + loop + "\n    step: " + step + "\n    with: [sign]\n"
}

func decide(t *testing.T, fx *fixture, addr factory.Address, decision, reason string) {
	t.Helper()
	digest, err := check.ArtifactDigest(fx.ws, []string{"specs/a.md"})
	if err != nil {
		t.Fatal(err)
	}
	a := check.Approval{Decision: decision, Digest: digest, By: "ana", At: time.Now(), Reason: reason}
	if err := check.SaveApproval(fx.ws, addr.Loop, addr.Step, "demo", "sign", a); err != nil {
		t.Fatal(err)
	}
}

func TestAMissingApprovalPausesTheRunAndAnApprovalResumesIt(t *testing.T) {
	fx := setup(t, withApproval("outer", "review"), passing)

	fx.start(Options{})

	if fx.run.Status != journal.Awaiting || fx.status(review) != journal.StepAwaiting {
		t.Fatalf("status = %s, review = %s; want the run waiting at review", fx.run.Status, fx.status(review))
	}
	if !strings.Contains(fx.run.Message, "factory approve") || !strings.Contains(fx.run.Message, fx.run.ID) {
		t.Errorf("message = %q, want what to do next", fx.run.Message)
	}
	sessions := len(fx.agent.tasks)

	decide(t, fx, review, check.Approved, "")
	resumed, err := journal.Load(fx.ws, fx.run.ID)
	if err != nil {
		t.Fatal(err)
	}
	fx.run = resumed
	fx.start(Options{})

	if fx.run.Status != journal.Completed {
		t.Errorf("status = %s (%s), want completed after the approval", fx.run.Status, fx.run.Message)
	}
	if len(fx.agent.tasks) != sessions {
		t.Errorf("%d new session(s) after the approval, want none", len(fx.agent.tasks)-sessions)
	}
}

func TestARejectionGoesBackToTheWorkAndTheNewResultNeedsApprovalAgain(t *testing.T) {
	fx := setup(t, withApproval("outer", "specify"), passing)
	fx.agent.do = func(n int, _ agent.Task) (agent.Result, error) {
		write(t, fx.ws, "specs/a.md", "ok, version "+string(rune('0'+n)))
		return agent.Result{Report: "Wrote the spec."}, nil
	}
	fx.start(Options{})
	if fx.run.Status != journal.Awaiting {
		t.Fatalf("status = %s, want the run waiting at specify", fx.run.Status)
	}

	decide(t, fx, specify, check.Rejected, "The refund rule is missing.")
	fx.start(Options{})

	if len(fx.agent.tasks) != 2 || !strings.Contains(fx.agent.tasks[1].Prompt, "The refund rule is missing.") {
		t.Fatalf("%d session(s); want a second one that is given the reason of the rejection", len(fx.agent.tasks))
	}
	if fx.run.Status != journal.Awaiting {
		t.Errorf("status = %s (%s), want waiting again: the rejection does not cover the new files", fx.run.Status, fx.run.Message)
	}
}

func TestFromSkipsTheStepsBeforeIt(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	fx.start(Options{From: &implement})

	if got := fx.agent.steps(); got != "inner/implement" {
		t.Errorf("agents worked on %q, want implement only", got)
	}
	if fx.status(specify) != journal.StepSkipped || fx.status(build) != journal.StepPassed || fx.run.Status != journal.Completed {
		t.Errorf("specify = %s, build = %s, run = %s; want specify skipped and the rest done", fx.status(specify), fx.status(build), fx.run.Status)
	}
}

func TestFromAStepThatRunsALoopStartsWithThatLoop(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	fx.start(Options{From: &build})

	if got := fx.agent.steps(); got != "inner/implement" || fx.status(specify) != journal.StepSkipped || fx.status(implement) != journal.StepPassed {
		t.Errorf("agents worked on %q, specify = %s, implement = %s; want the loop of build run", got, fx.status(specify), fx.status(implement))
	}
}

func TestFromAnUnknownStepIsAnError(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	err := fx.runner.Run(context.Background(), fx.run, Options{From: &factory.Address{Loop: "outer", Step: "deploy"}})

	if err == nil || !strings.Contains(err.Error(), "outer/deploy") {
		t.Errorf("err = %v, want one naming the unknown step", err)
	}
}

func TestUntilStopsTheRunAndAResumeDoesNotRepeatPassedSteps(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	fx.start(Options{Until: &specify})

	if fx.run.Status != journal.Stopped || fx.agent.steps() != "outer/specify" {
		t.Fatalf("status = %s, agents worked on %q; want the run stopped after specify", fx.run.Status, fx.agent.steps())
	}

	fx.start(Options{})

	if fx.run.Status != journal.Completed || fx.agent.steps() != "outer/specify inner/implement" {
		t.Errorf("status = %s, agents worked on %q; want the rest done and specify not repeated", fx.run.Status, fx.agent.steps())
	}
}

func TestAResumedRunStartsAFailedStepWithItsGate(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	fx.agent.do = func(int, agent.Task) (agent.Result, error) {
		write(t, fx.ws, "specs/a.md", "bad")
		return agent.Result{}, nil
	}
	fx.start(Options{})
	if fx.run.Status != journal.Failed {
		t.Fatalf("status = %s, want failed", fx.run.Status)
	}
	sessions := len(fx.agent.tasks)

	// A person repairs the file by hand and resumes.
	write(t, fx.ws, "specs/a.md", "ok")
	fx.agent.do = func(int, agent.Task) (agent.Result, error) {
		write(t, fx.ws, "app/code.txt", "v2")
		return agent.Result{}, nil
	}
	fx.start(Options{})

	if fx.run.Status != journal.Completed {
		t.Fatalf("status = %s (%s), want completed", fx.run.Status, fx.run.Message)
	}
	if got := fx.agent.steps(); len(fx.agent.tasks) != sessions+1 || !strings.HasSuffix(got, "inner/implement") {
		t.Errorf("agents worked on %q; want no new session at specify, whose gate now passes", got)
	}
}

func TestEveryAttemptIsRecordedOnDisk(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	fx.start(Options{})

	for _, name := range []string{"001-outer-specify/system.md", "001-outer-specify/task.md", "001-outer-specify/report.md", "001-outer-specify/gate.json", "run.json"} {
		if _, err := os.Stat(filepath.Join(fx.run.Dir(), filepath.FromSlash(name))); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
	saved, err := journal.Load(fx.ws, fx.run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != journal.Completed || len(saved.Attempts) != len(fx.run.Attempts) {
		t.Errorf("saved run = %s with %d attempts, want what the run ended with", saved.Status, len(saved.Attempts))
	}
}

func TestAttemptsAreNumberedInTheOrderTheyHappen(t *testing.T) {
	fx := setup(t, contractYAML, passing)

	fx.start(Options{})

	var got []string
	for i, a := range fx.run.Attempts {
		if a.Seq != i+1 {
			t.Errorf("attempt %d has seq %d", i+1, a.Seq)
		}
		got = append(got, a.Dir)
	}
	want := "001-outer-specify 002-inner-implement 003-inner-verify 004-outer-build 005-outer-review"
	if strings.Join(got, " ") != want {
		t.Errorf("attempts = %v, want %s: the gate of build comes after the loop it runs", got, want)
	}
}

func TestRefusedToolCallsAreRecorded(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	good := fx.agent.do
	fx.agent.do = func(n int, task agent.Task) (agent.Result, error) {
		result, err := good(n, task)
		result.Denied = []string{"Bash: mkdir -p specs"}
		return result, err
	}

	fx.start(Options{})

	if got := fx.run.Attempts[0].Agent.Denied; len(got) != 1 || got[0] != "Bash: mkdir -p specs" {
		t.Errorf("denied = %q, want the refused call", got)
	}
	if !strings.Contains(fx.agent.tasks[0].System, "You have these tools and no others: `Read`, `Glob`, `Grep`, `Edit`, `Write`.") {
		t.Error("the agent was not told which tools it has")
	}
}

func TestACancelledRunStopsAndCanBeResumed(t *testing.T) {
	fx := setup(t, contractYAML, passing)
	ctx, cancel := context.WithCancel(context.Background())
	fx.agent.do = func(int, agent.Task) (agent.Result, error) {
		cancel()
		return agent.Result{}, context.Canceled
	}

	if err := fx.runner.Run(ctx, fx.run, Options{}); err != nil {
		t.Fatal(err)
	}

	if fx.run.Status != journal.Stopped || len(fx.agent.tasks) != 1 {
		t.Errorf("status = %s after %d session(s), want stopped after one", fx.run.Status, len(fx.agent.tasks))
	}
}
