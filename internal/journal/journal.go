// Package journal records a run of the factory on disk, under
// .factory/runs/<id>/ in the workspace. The record is what makes a run
// resumable and what a person reads to see what every agent was told and did.
package journal

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
)

// Statuses of a run.
const (
	Running   = "running"
	Completed = "completed"
	Stopped   = "stopped"           // ended on request before the last step; resumable
	Awaiting  = "awaiting-approval" // a gate waits for a person; resumable
	Failed    = "failed"
)

// Statuses of a step within a run.
const (
	StepTodo     = "todo"
	StepPassed   = "passed"
	StepFailed   = "failed"
	StepAwaiting = "awaiting-approval"
	StepSkipped  = "skipped" // left out on request; its gate did not run
)

// Reasons a run failed.
const (
	ReasonGate      = "gate"      // a gate still failed after the last attempt
	ReasonIntegrity = "integrity" // an agent changed a protected file
	ReasonBudget    = "budget"    // the run's budget is used up
)

var runsDir = filepath.Join(".factory", "runs")

// Run is the record of one change going through the factory.
type Run struct {
	ID      string `json:"id"`
	Request string `json:"request"`
	Status  string `json:"status"`
	// Reason and Message say why a run failed or stopped.
	Reason    string    `json:"reason,omitempty"`
	Message   string    `json:"message,omitempty"`
	StartedAt time.Time `json:"started_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CostUSD   float64   `json:"cost_usd"`
	// Steps is the current state of every step, in the order the factory
	// reaches its gates.
	Steps []*Step `json:"steps"`
	// Attempts is everything that happened, oldest first. It only grows.
	Attempts []Attempt `json:"attempts"`

	dir string
}

// Step is where one step stands. When a loop is run again, its steps start
// over and this state is reset; the history stays in Run.Attempts.
type Step struct {
	Loop   string `json:"loop"`
	Step   string `json:"step"`
	Status string `json:"status"`
	// Attempts counts how often the step's work was done since it last
	// started over.
	Attempts int `json:"attempts"`
	// WorkDone says the work was done at least once, so a resumed run starts
	// with the step's gate.
	WorkDone bool `json:"work_done"`
	// Report is the last message of the agent whose work passed the gate.
	Report string `json:"report,omitempty"`
}

// Address is the step's address in the factory.
func (s *Step) Address() factory.Address { return factory.Address{Loop: s.Loop, Step: s.Step} }

// Attempt is one pass through a step: the agent session, when one ran, and
// the gate result, when the gate ran.
type Attempt struct {
	Seq     int          `json:"seq"`
	Loop    string       `json:"loop"`
	Step    string       `json:"step"`
	Attempt int          `json:"attempt"`
	Agent   *AgentRecord `json:"agent,omitempty"`
	Gate    *gate.Result `json:"gate,omitempty"`
	// Dir holds the attempt's prompt, report and gate result, relative to
	// the run's directory.
	Dir string `json:"dir"`
}

// AgentRecord is what one agent session cost and how it ended.
type AgentRecord struct {
	SessionID  string  `json:"session_id,omitempty"`
	CostUSD    float64 `json:"cost_usd"`
	Turns      int     `json:"turns"`
	DurationMS int64   `json:"duration_ms"`
	// Denied names the tool calls the step's permission rules refused.
	Denied []string `json:"denied,omitempty"`
	Error  string   `json:"error,omitempty"`
}

// Create starts the record of a new run with one step per address of walk.
// The id is the start time followed by four random hex digits, so ids sort
// by age.
func Create(workspace, request string, walk []factory.Address, now time.Time) (*Run, error) {
	suffix := make([]byte, 2)
	if _, err := rand.Read(suffix); err != nil {
		return nil, err
	}
	run := &Run{
		ID:        now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(suffix),
		Request:   request,
		Status:    Running,
		StartedAt: now.UTC(),
		UpdatedAt: now.UTC(),
		Steps:     make([]*Step, 0, len(walk)),
		Attempts:  []Attempt{},
	}
	for _, addr := range walk {
		run.Steps = append(run.Steps, &Step{Loop: addr.Loop, Step: addr.Step, Status: StepTodo})
	}
	run.dir = filepath.Join(workspace, runsDir, run.ID)
	if err := os.MkdirAll(run.dir, 0o755); err != nil {
		return nil, err
	}
	return run, run.Save()
}

// Load reads the record of run id.
func Load(workspace, id string) (*Run, error) {
	if id == "" || !filepath.IsLocal(id) || filepath.Base(id) != id {
		return nil, fmt.Errorf("%q is not a run id", id)
	}
	dir := filepath.Join(workspace, runsDir, id)
	raw, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no run %s in %s", id, filepath.Join(workspace, runsDir))
	}
	if err != nil {
		return nil, err
	}
	var run Run
	if err := json.Unmarshal(raw, &run); err != nil {
		return nil, fmt.Errorf("run %s: %w", id, err)
	}
	run.dir = dir
	return &run, nil
}

// Latest reads the record of the newest run in the workspace.
func Latest(workspace string) (*Run, error) {
	entries, err := os.ReadDir(filepath.Join(workspace, runsDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() {
			ids = append(ids, e.Name())
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("no runs in %s: start one with `factory produce`", workspace)
	}
	return Load(workspace, slices.Max(ids))
}

// Save writes the record. It replaces the file in one step, so a reader
// never sees half a record.
func (r *Run) Save() error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(r.dir, "run.json.tmp")
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(r.dir, "run.json"))
}

// Dir is the directory that holds the run's record.
func (r *Run) Dir() string { return r.dir }

// Step returns the state of the step at addr, or nil when the run has none.
func (r *Run) Step(addr factory.Address) *Step {
	for _, s := range r.Steps {
		if s.Loop == addr.Loop && s.Step == addr.Step {
			return s
		}
	}
	return nil
}

// WriteFile stores content at rel inside the run's directory.
func (r *Run) WriteFile(rel, content string) error {
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("%q is not a path inside the run", rel)
	}
	path := filepath.Join(r.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
