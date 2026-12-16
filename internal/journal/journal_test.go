package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
)

var walk = []factory.Address{{Loop: "outer", Step: "specify"}, {Loop: "outer", Step: "review"}}

func at(hour int) time.Time { return time.Date(2026, 12, 16, hour, 15, 30, 0, time.UTC) }

func TestCreateStartsARunWithOneStepPerGate(t *testing.T) {
	ws := t.TempDir()

	run, err := Create(ws, "Add a loyalty programme.", walk, at(21))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(run.ID, "20261216-211530-") || len(run.ID) != len("20261216-211530-a3f1") {
		t.Errorf("id = %q, want the start time and four hex digits", run.ID)
	}
	if run.Status != Running || len(run.Steps) != 2 || run.Steps[1].Status != StepTodo || run.Steps[1].Step != "review" {
		t.Errorf("run = %+v, want a running run with two steps to do", run)
	}
	if _, err := os.Stat(filepath.Join(ws, ".factory", "runs", run.ID, "run.json")); err != nil {
		t.Errorf("run.json was not written: %v", err)
	}
}

func TestARunSurvivesSaveAndLoad(t *testing.T) {
	ws := t.TempDir()
	run, err := Create(ws, "Add a loyalty programme.", walk, at(21))
	if err != nil {
		t.Fatal(err)
	}
	step := run.Step(walk[0])
	step.Status, step.Attempts, step.WorkDone, step.Report = StepPassed, 2, true, "Wrote UC-003."
	run.CostUSD = 1.25
	run.Attempts = append(run.Attempts, Attempt{
		Seq: 1, Loop: "outer", Step: "specify", Attempt: 1, Dir: "01-outer-specify/attempt-1",
		Agent: &AgentRecord{SessionID: "s-1", CostUSD: 1.25, Turns: 9},
		Gate:  &gate.Result{Loop: "outer", Step: "specify", Status: gate.StatusPass},
	})
	if err := run.Save(); err != nil {
		t.Fatal(err)
	}

	got, err := Load(ws, run.ID)
	if err != nil {
		t.Fatal(err)
	}

	loaded := got.Step(walk[0])
	if loaded == nil || loaded.Status != StepPassed || loaded.Attempts != 2 || !loaded.WorkDone || loaded.Report != "Wrote UC-003." {
		t.Errorf("step = %+v, want what was saved", loaded)
	}
	if got.CostUSD != 1.25 || len(got.Attempts) != 1 || got.Attempts[0].Agent.SessionID != "s-1" || !got.Attempts[0].Gate.Passed() {
		t.Errorf("run = %+v, want cost and the recorded attempt", got)
	}
	if got.Dir() != run.Dir() {
		t.Errorf("dir = %q, want %q", got.Dir(), run.Dir())
	}
}

func TestLatestIsTheNewestRun(t *testing.T) {
	ws := t.TempDir()
	if _, err := Create(ws, "first", walk, at(9)); err != nil {
		t.Fatal(err)
	}
	newest, err := Create(ws, "second", walk, at(21))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(ws, "between", walk, at(15)); err != nil {
		t.Fatal(err)
	}

	got, err := Latest(ws)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != newest.ID {
		t.Errorf("latest = %s (%q), want %s", got.ID, got.Request, newest.ID)
	}
}

func TestMissingRunsAreReported(t *testing.T) {
	ws := t.TempDir()

	if _, err := Latest(ws); err == nil || !strings.Contains(err.Error(), "factory produce") {
		t.Errorf("Latest err = %v, want one that says how to start a run", err)
	}
	if _, err := Load(ws, "20261216-000000-abcd"); err == nil || !strings.Contains(err.Error(), "no run") {
		t.Errorf("Load err = %v, want one that says the run does not exist", err)
	}
	if _, err := Load(ws, "../elsewhere"); err == nil {
		t.Error("an id that leaves the runs directory was accepted")
	}
}

func TestWriteFileStaysInsideTheRun(t *testing.T) {
	ws := t.TempDir()
	run, err := Create(ws, "x", walk, at(21))
	if err != nil {
		t.Fatal(err)
	}

	if err := run.WriteFile("01-outer-specify/attempt-1/task.md", "# Task"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(run.Dir(), "01-outer-specify", "attempt-1", "task.md"))
	if err != nil || string(got) != "# Task" {
		t.Errorf("file = %q, err = %v", got, err)
	}
	if err := run.WriteFile("../escape.md", "x"); err == nil {
		t.Error("a path outside the run was accepted")
	}
}
