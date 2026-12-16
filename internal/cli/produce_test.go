package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/agent"
)

// writingAgent does what the specify step's agent would: it writes a spec.
type writingAgent struct {
	ws       string
	sessions int
}

func (w *writingAgent) Run(_ context.Context, task agent.Task) (agent.Result, error) {
	w.sessions++
	path := filepath.Join(task.Workspace, "specs", "b.md")
	if err := os.WriteFile(path, []byte("# B\n"), 0o644); err != nil {
		return agent.Result{}, err
	}
	return agent.Result{SessionID: "s-1", Report: "Wrote specs/b.md.", CostUSD: 0.25, Turns: 4}, nil
}

// withSignOff adds an approval check at the gate of outer/review.
var withSignOff = strings.Replace(contractYAML, "extends:\n",
	"  sign:\n    type: approval\n    artifacts: [\"specs/*.md\"]\nextends:\n  - loop: outer\n    step: review\n    with: [sign]\n", 1)

func install(t *testing.T, ws, contract string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(ws, "apm_modules/_local/demo/contract.yaml"), []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
}

func produce(ws string, worker agent.Agent, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	app := App{Stdout: &out, Stderr: &errOut, Judge: fakeJudge{score: 0.9}, Agent: worker}
	code = app.Run(append(args, "--workspace", ws))
	return code, out.String(), errOut.String()
}

func TestProduceRunsAChangeThroughTheFactory(t *testing.T) {
	ws := workspace(t, passing)
	worker := &writingAgent{}

	code, stdout, stderr := produce(ws, worker, "produce", "Customers can cancel an order.")

	if code != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if worker.sessions != 1 {
		t.Errorf("%d agent session(s), want 1: only outer/specify has guidance", worker.sessions)
	}
	for _, want := range []string{"run 2", "step outer/specify: agent started, attempt 1 of 3", "gate outer/review: PASS", ": completed", "$0.25 in 1 agent session(s)"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(ws, ".factory", "runs")); err != nil || len(entries) != 1 {
		t.Errorf("runs recorded: %v, err %v; want one", entries, err)
	}
}

func TestProduceJSONPrintsTheRunAndKeepsProgressOffStdout(t *testing.T) {
	ws := workspace(t, passing)

	code, stdout, stderr := produce(ws, &writingAgent{}, "produce", "Customers can cancel an order.", "--json")

	var run struct {
		Status string `json:"status"`
		Steps  []any  `json:"steps"`
	}
	if err := json.Unmarshal([]byte(stdout), &run); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if code != 0 || run.Status != "completed" || len(run.Steps) != 5 || !strings.Contains(stderr, "agent started") {
		t.Errorf("code=%d status=%q steps=%d stderr=%q", code, run.Status, len(run.Steps), stderr)
	}
}

func TestProduceFailsWhenAGateCannotBeRepaired(t *testing.T) {
	ws := workspace(t, failing)

	code, stdout, _ := produce(ws, &writingAgent{}, "produce", "Customers can cancel an order.")

	if code != 1 || !strings.Contains(stdout, ": failed") || !strings.Contains(stdout, "gate inner/verify failed") {
		t.Errorf("code=%d, want 1 with the failed gate named:\n%s", code, stdout)
	}
}

func TestProduceNeedsARequest(t *testing.T) {
	ws := workspace(t, passing)

	for _, args := range [][]string{{"produce"}, {"produce", "  "}, {"produce", "x", "--from", "outer/deploy"}, {"produce", "x", "--until", "review"}} {
		if code, _, stderr := produce(ws, &writingAgent{}, args...); code != 2 || stderr == "" {
			t.Errorf("%v: code=%d stderr=%q, want a configuration error", args, code, stderr)
		}
	}
}

func TestProduceReadsTheRequestFromAFile(t *testing.T) {
	ws := workspace(t, passing)
	file := filepath.Join(t.TempDir(), "request.md")
	if err := os.WriteFile(file, []byte("Customers can cancel an order.\nBefore dispatch only.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, _ := produce(ws, &writingAgent{}, "produce", "--request-file", file)

	if code != 0 || !strings.Contains(stdout, "request: Customers can cancel an order. ...") {
		t.Errorf("code=%d stdout=%q", code, stdout)
	}
}

func TestProduceRejectsRunnerSettingsForAnUnknownStep(t *testing.T) {
	ws := workspace(t, passing)
	settings := "apiVersion: factory-runner/v1alpha1\nkind: Runner\nsteps:\n  inner/deploy:\n    max_attempts: 2\n"
	if err := os.WriteFile(filepath.Join(ws, "runner.yaml"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := produce(ws, &writingAgent{}, "produce", "x")

	if code != 2 || !strings.Contains(stderr, "inner/deploy") {
		t.Errorf("code=%d stderr=%q, want exit 2 naming the step", code, stderr)
	}
}

func TestProduceStopsWhereAskedAndResumes(t *testing.T) {
	ws := workspace(t, passing)
	worker := &writingAgent{}

	code, stdout, _ := produce(ws, worker, "produce", "x", "--until", "outer/specify")
	if code != 0 || !strings.Contains(stdout, ": stopped") {
		t.Fatalf("code=%d stdout=%q, want a stopped run", code, stdout)
	}

	code, stdout, _ = produce(ws, worker, "produce", "--resume", "latest")
	if code != 0 || !strings.Contains(stdout, ": completed") || worker.sessions != 1 {
		t.Errorf("code=%d sessions=%d stdout=%q, want the run completed without a second session", code, worker.sessions, stdout)
	}

	if code, _, stderr := produce(ws, worker, "produce", "--resume", "latest"); code != 2 || !strings.Contains(stderr, "nothing to resume") {
		t.Errorf("resuming a completed run: code=%d stderr=%q", code, stderr)
	}
}

func TestAnApprovalPausesTheRunUntilAPersonApproves(t *testing.T) {
	ws := workspace(t, passing)
	install(t, ws, withSignOff)
	worker := &writingAgent{}

	code, stdout, _ := produce(ws, worker, "produce", "Customers can cancel an order.")
	if code != 3 || !strings.Contains(stdout, ": awaiting-approval") || !strings.Contains(stdout, "pending demo/sign") {
		t.Fatalf("code=%d, want 3 with the run waiting:\n%s", code, stdout)
	}

	code, stdout, stderr := produce(ws, worker, "approve", "--by", "ana")
	if code != 0 || !strings.Contains(stdout, "approved demo/sign at gate outer/review for ana: 2 file(s)") || !strings.Contains(stdout, "factory produce --resume ") {
		t.Fatalf("approve: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	code, stdout, _ = produce(ws, worker, "produce", "--resume", "latest")
	if code != 0 || !strings.Contains(stdout, ": completed") || worker.sessions != 1 {
		t.Errorf("code=%d sessions=%d, want the run completed without new work:\n%s", code, worker.sessions, stdout)
	}
}

func TestARejectionNeedsAReasonAndFailsAGateWithoutWork(t *testing.T) {
	ws := workspace(t, passing)
	install(t, ws, withSignOff)
	worker := &writingAgent{}
	produce(ws, worker, "produce", "x")

	if code, _, stderr := produce(ws, worker, "approve", "--reject"); code != 2 || !strings.Contains(stderr, "--reason") {
		t.Errorf("reject without reason: code=%d stderr=%q", code, stderr)
	}

	code, stdout, _ := produce(ws, worker, "approve", "--reject", "--reason", "UC-002 has no test.", "--by", "ana")
	if code != 0 || !strings.Contains(stdout, "rejected demo/sign") {
		t.Fatalf("reject: code=%d stdout=%q", code, stdout)
	}

	code, stdout, _ = produce(ws, worker, "produce", "--resume", "latest")
	if code != 1 || !strings.Contains(stdout, "UC-002 has no test.") || !strings.Contains(stdout, "[rejected by ana]") {
		t.Errorf("code=%d, want the run failed with the reason shown:\n%s", code, stdout)
	}
}

func TestApproveNamesWhatItCannotDo(t *testing.T) {
	ws := workspace(t, passing)

	cases := map[string][]string{
		"no runs":                    {"approve"},
		"half an address":            {"approve", "--loop", "outer"},
		"an unknown gate":            {"approve", "--loop", "outer", "--step", "deploy"},
		"a gate without an approval": {"approve", "--loop", "outer", "--step", "review"},
	}
	for name, args := range cases {
		if code, _, stderr := produce(ws, nil, args...); code != 2 || stderr == "" {
			t.Errorf("%s: code=%d stderr=%q, want a configuration error", name, code, stderr)
		}
	}

	install(t, ws, withSignOff)
	if code, _, stderr := produce(ws, nil, "approve", "--loop", "outer", "--step", "review", "--check", "demo/other"); code != 2 || !strings.Contains(stderr, "demo/other") {
		t.Errorf("an unknown check: code=%d stderr=%q", code, stderr)
	}
}

func TestGateWaitsForAnApprovalWithExitCode3(t *testing.T) {
	ws := workspace(t, passing)
	install(t, ws, withSignOff)

	code, stdout, _ := produce(ws, nil, "gate", "--loop", "outer", "--step", "review")
	if code != 3 || !strings.Contains(stdout, "gate outer/review: PENDING") {
		t.Fatalf("code=%d stdout=%q, want a pending gate", code, stdout)
	}
	if code, stdout, _ := produce(ws, nil, "run"); code != 3 || !strings.Contains(stdout, "PENDING") {
		t.Errorf("run: code=%d, want 3 at the pending gate:\n%s", code, stdout)
	}

	if code, _, stderr := produce(ws, nil, "approve", "--loop", "outer", "--step", "review"); code != 0 {
		t.Fatalf("approve: code=%d stderr=%q", code, stderr)
	}
	if code, stdout, _ := produce(ws, nil, "gate", "--loop", "outer", "--step", "review"); code != 0 || !strings.Contains(stdout, "pass    demo/sign (approval, block)") {
		t.Errorf("after approval: code=%d stdout=%q", code, stdout)
	}

	// A change to the approved files makes the gate ask again.
	if err := os.WriteFile(filepath.Join(ws, "specs", "a.md"), []byte("# A, changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := produce(ws, nil, "gate", "--loop", "outer", "--step", "review"); code != 3 {
		t.Errorf("after a change: code=%d, want 3 again", code)
	}
}

func TestPlanShowsAnApprovalAsASignOff(t *testing.T) {
	ws := workspace(t, passing)
	install(t, ws, withSignOff)

	code, stdout, _ := produce(ws, nil, "plan")

	if code != 0 || !strings.Contains(stdout, "demo/sign  approval  block  sign-off by a person") {
		t.Errorf("code=%d stdout=%q", code, stdout)
	}
}

func TestStatusShowsTheLatestRun(t *testing.T) {
	ws := workspace(t, passing)

	if code, _, stderr := produce(ws, nil, "status"); code != 2 || !strings.Contains(stderr, "factory produce") {
		t.Errorf("without runs: code=%d stderr=%q", code, stderr)
	}

	produce(ws, &writingAgent{}, "produce", "Customers can cancel an order.")
	code, stdout, _ := produce(ws, nil, "status")

	for _, want := range []string{": completed", "request: Customers can cancel an order.", "passed            outer/specify  (1 agent session(s))", "passed            outer/review\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("status lacks %q:\n%s", want, stdout)
		}
	}
	if code != 0 {
		t.Errorf("code=%d, want 0", code)
	}
}
