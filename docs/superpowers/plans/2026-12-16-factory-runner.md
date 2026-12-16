# Factory Runner Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `factory produce "<request>"` runs a change through the factory: one `claude -p` agent per step, the step's gate after it, findings back to the agent until the gate passes.

**Architecture:** New packages beside the engine, each with one purpose; the agent sits behind an interface as the judge does. The engine changes only for the `approval` component type and three new commands. All run state lives in the workspace and in `.factory/`.

**Tech Stack:** Go 1.25, cobra, `go.yaml.in/yaml/v3`, `santhosh-tekuri/jsonschema/v6`, `bmatcuk/doublestar/v4`, Claude Code CLI 2.1, Microsoft APM 0.27.

**Spec:** [`../specs/2026-12-16-factory-runner-design.md`](../specs/2026-12-16-factory-runner-design.md)

**Status:** done on 2026-12-16. All eleven tasks are built and verified. See [Result](#result).

## Global Constraints

- Contract format as it stands on disk: `components` and `extends[].with`, `apiVersion: fgc/v1alpha1`.
- `factory.yaml` and `schemas/factory.schema.yaml` do not change.
- Tests never call the real `claude` CLI. They use a fake `agent.Agent`, a fake `check.Judge` and fixture validators.
- Every task ends with `gofmt -l .`, `go vet ./...` and `go test ./...` clean.
- The folder is not a git repository: there are no commit steps.
- Another session edits this repository. Re-read a shared file immediately before editing it; keep the edit small.
- Protected paths, verbatim: `apm_modules/`, `apm.lock.yaml`, `apm.yml`, `factory.yaml`, `runner.yaml`, `.factory/`, `.claude/`.
- Exit codes: `0` passed or completed, `1` failed, `2` configuration error, `3` waiting for approval.

## File map

| File | Responsibility |
|---|---|
| `internal/guard/guard.go` | Hash protected paths; compare two snapshots |
| `internal/runcfg/runcfg.go`, `schemas/runner.schema.yaml` | Load `runner.yaml`; settings of one step |
| `internal/agent/agent.go` | `Agent`, `Task`, `Result` |
| `internal/agent/claudecli/claudecli.go` | The `claude -p` backend |
| `internal/check/approval.go` | Approval store, artifact digest, `ApprovalRunner` |
| `internal/gate/artifacts.go` | Exported artifact expansion for `factory approve` |
| `internal/journal/journal.go` | `.factory/runs/<id>/`: create, load, save, latest |
| `internal/prompt/prompt.go` | System prompt and task of one attempt |
| `internal/runner/runner.go` | Walk the factory; apply the retry rule |
| `internal/cli/produce.go` | Commands `produce`, `approve`, `status` |
| `packages/go-tdd/`, `packages/sign-off/` | Example packages |
| `examples/shop/` | A workspace with all three packages and a `runner.yaml` |

Shared files that get small edits: `schemas/contract.schema.yaml`, `schemas/schemas.go`, `internal/contract/contract.go`, `internal/check/check.go`, `internal/gate/resolve.go`, `internal/gate/run.go`, `internal/report/report.go`, `internal/cli/cli.go`, `docs/federated-gate-contracts.md`, `docs/run-the-factory.md`, `README.md`.

## Tasks

### Task 1: Gate integrity (`internal/guard`)

**Produces:**

```go
var Protected = []string{"apm_modules/", "apm.lock.yaml", "apm.yml", "factory.yaml", "runner.yaml", ".factory/", ".claude/"}
type Snapshot map[string]string                                   // slash path relative to the workspace -> sha256 hex
func Take(workspace string, paths []string) (Snapshot, error)     // a path that does not exist adds nothing
func Diff(before, after Snapshot) []string                        // changed, added and removed paths, sorted
```

- [ ] Tests: a changed file, an added file and a removed file under a protected directory each appear in `Diff`; a file outside the protected paths does not; a missing protected path is not an error; a symlink is hashed by its target name, not followed.
- [ ] Implement, run the tests.

### Task 2: Runner settings (`internal/runcfg`)

**Produces:**

```go
type Settings struct { Model string; Tools []string; MaxAttempts int; BudgetUSD float64; Timeout time.Duration }
type Config struct { BudgetUSD float64 /* run */ }
func Default() *Config
func Load(path string, f *factory.Factory) (*Config, error)       // a missing file gives Default()
func Parse(src []byte, f *factory.Factory) (*Config, error)
func (c *Config) For(addr factory.Address) Settings
```

- [ ] `schemas/runner.schema.yaml` (`$id: urn:factory-runner:schema:runner:v1alpha1`), embedded as `schemas.Runner`.
- [ ] Tests: built-in defaults (tools `Read, Glob, Grep, Edit, Write`, 3 attempts, 30 minutes); `defaults` override them; a step entry overrides one field and inherits the rest; `tools` is replaced as a whole; an unknown key and a key that names no step are rejected; a missing file gives the defaults.

### Task 3: Agent backend (`internal/agent`, `internal/agent/claudecli`)

**Produces:**

```go
type Task struct { Workspace, System, Prompt, Model string; Tools, Protected []string; BudgetUSD float64; Timeout time.Duration }
type Result struct { SessionID, Report string; CostUSD float64; Turns int; Denied []string; Duration time.Duration }
type Agent interface { Run(ctx context.Context, task Task) (Result, error) }   // a Result with cost may accompany an error
```

- [ ] Tests with a stubbed command runner: the exact argument list (`-p --safe-mode --disable-slash-commands --output-format json --permission-mode acceptEdits --permission-prompts none --allowedTools ... --disallowedTools "Edit(apm_modules/**)" "Write(apm_modules/**)" "Edit(factory.yaml)" ... --append-system-prompt-file <file>` plus `--model` and `--max-budget-usd` only when set); the task goes to stdin and the working directory is the workspace; a success result maps to `Result`; `is_error: true` is an error that keeps the cost; output that is not JSON is an error; a timeout is an error.

### Task 4: Approval component type

**Produces:**

```go
// contract
const TypeApproval = "approval"                                    // Component.IsCheck() is true for it
// check
const StatusPending Status = "pending"
type Outcome struct { ...; Pending bool }
type Approval struct { Decision, Digest, By string; At time.Time; Reason string }
const ( Approved = "approved"; Rejected = "rejected" )
func ArtifactDigest(workspace string, artifacts []string) (string, error)
func SaveApproval(workspace, loop, step, pkg, id string, a Approval) error
func LoadApproval(workspace, loop, step, pkg, id string) (*Approval, error)   // nil when none is recorded
type ApprovalRunner struct{}
// gate
const StatusPending = "pending"
type Runners struct { Validator, Judge, Approval check.Runner }
func Artifacts(workspace string, patterns []string) ([]string, error)
```

- [ ] Schema: `approval` in the `type` enum; it requires `artifacts` and forbids `run` and `judge`.
- [ ] Tests: a contract with an approval component loads, and one with `run` on it is rejected; no record gives `pending`; an approval for the current digest passes; an approval for older content is `pending` again; a rejection fails with the reason as finding; approvals run after judges and are `skipped` after a blocking failure; a gate with a blocking pending approval has status `pending`; under `warn` a pending approval is reported as `warn` and the gate passes.

### Task 5: Journal (`internal/journal`)

**Produces:**

```go
const ( Running = "running"; Completed = "completed"; Stopped = "stopped"; Awaiting = "awaiting-approval"; Failed = "failed" )
const ( StepTodo = "todo"; StepPassed = "passed"; StepFailed = "failed"; StepAwaiting = "awaiting-approval"; StepSkipped = "skipped" )
type Run struct { ID, Request, Status, Reason, Message string; StartedAt, UpdatedAt time.Time; CostUSD float64; Steps []*Step; Attempts []Attempt }
type Step struct { Loop, Step, Status string; Attempts int; WorkDone bool; Report string }
type Attempt struct { Seq int; Loop, Step string; Attempt int; Agent *AgentRecord; Gate *gate.Result; Dir string }
type AgentRecord struct { SessionID string; CostUSD float64; Turns int; DurationMS int64; Denied []string; Error string }
func Create(workspace, request string, walk []factory.Address, now time.Time) (*Run, error)
func Load(workspace, id string) (*Run, error)
func Latest(workspace string) (*Run, error)
func (r *Run) Save() error
func (r *Run) Step(addr factory.Address) *Step
func (r *Run) WriteFile(rel, content string) error
```

- [ ] Tests: create, save and load round-trip; `Latest` returns the newest id; `Load` of an unknown id says so; `WriteFile` writes under the run's directory.

### Task 6: Prompts (`internal/prompt`)

**Produces:**

```go
type Report struct { Step, Text string }
type Input struct { Addr factory.Address; Description, Request string; Brief *step.Brief; Plan gate.Plan; Protected []string
                    Attempt, MaxAttempts int; Reports []Report; Findings, Rework string }
func System(in Input) string
func Task(in Input) string
```

- [ ] Tests: the system prompt names the step, every protected path, every check of the gate with its description and patterns, every instruction and skill with its content and the skill's folder; the task holds the request, the attempt number, earlier reports and, when set, the findings and the rework findings; a long report is cut.

### Task 7: Runner (`internal/runner`)

**Produces:**

```go
type Runner struct { Workspace string; Factory *factory.Factory; Packages []apm.Package; Config *runcfg.Config
                     Agent agent.Agent; Runners gate.Runners; Protected []string; Log io.Writer }
type Options struct { From, Until *factory.Address }
func (r *Runner) Run(ctx context.Context, run *journal.Run, opts Options) error   // the outcome is run.Status
```

- [ ] Tests, each against a temporary workspace with a fake agent: a step without guidance starts no agent; a gate that fails once and then passes costs two sessions and the second task holds the findings; attempts exhausted fails the run with reason `gate`; a failed gate at a step without work fails at once; the gate of a loop step fails once, the loop reruns and its agents get the rework findings; an agent error counts as an attempt and the gate is not run; a changed protected file fails the run with reason `integrity`; the run budget stops the run with reason `budget`; a pending approval pauses, an approval then resumes without repeating the work, a rejection sends the reason back; `From` skips earlier steps; `Until` stops with status `stopped`; a resumed run does not repeat passed steps.

### Task 8: Commands (`internal/cli`)

- [ ] `produce`, `approve`, `status` in `internal/cli/produce.go`; `App.Agent` overrides the backend in tests; `gate` and `run` return exit code 3 for a pending gate.
- [ ] Tests through `App.Run`: `produce` completes with a fake agent and prints the run id; `produce` pauses with exit code 3 at an approval, `approve` records it, `produce --resume` completes; `approve --reject` needs `--reason`; `status` prints the steps of the latest run; an unknown step in `runner.yaml` gives exit code 2; `gate` on a pending approval gives exit code 3.

### Task 9: Example packages and workspace

- [ ] `packages/go-tdd`: three instructions, three validators with tests in a nested module, contract.
- [ ] `packages/sign-off`: contract with one approval component.
- [ ] `examples/shop`: `apm.yml`, `factory.yaml`, `runner.yaml`. `apm install` there, then `factory validate` and `factory plan` show all three packages.

### Task 10: Documents

- [ ] `docs/run-the-factory.md`: a section on `produce`, `approve`, `status` and `runner.yaml`.
- [ ] `docs/federated-gate-contracts.md`: the `approval` type and its three host rules.
- [ ] `README.md`: status table and the example contract's neighbours stay true.

### Task 11: Live run

- [ ] In a scratch copy of `examples/shop` with the run budget set: `factory produce` from a change request to the paused release gate, `factory approve`, `factory produce --resume` to `completed`. Record cost, sessions and attempts per step.

## Result

| Check | Outcome |
|---|---|
| `gofmt -l .`, `go vet ./...` | Clean, in the engine and in `packages/go-tdd` |
| `go test -race ./...` | All pass: 15 packages in the engine, 3 in `go-tdd`, 4 in `spec-as-code` |
| `factory validate` in the root workspace | Unchanged: `factory.yaml and 1 contract(s) are valid` |
| `factory validate` and `factory plan` in `examples/shop/` | Three contracts valid; every package shows at the steps it extends |
| Live run, in a scratch copy of `examples/shop/`, model `sonnet` | From the request to a paused release gate in 4 agent sessions for $0.57. Every gate passed at the first attempt. Exit code 3 |
| `factory approve`, then `factory produce --resume latest` | The release gate passed without a new session; the run completed. Exit code 0 |
| Live rework: the points calculation broken by hand, then `factory produce --from inner/refine --until outer/build` | `outer/build` failed on `go test`, the inner loop ran again, the implement agent repaired the one line from the findings, `outer/build` passed. 2 sessions, $0.11 |

What differs from the plan as written:

- Attempt directories are `<nnn>-<loop>-<step>/`, numbered across the whole run, not `<nn>-<loop>-<step>/attempt-<n>/`. A loop that runs again starts its steps' attempt counts over, so the nested form would have overwritten files.
- The record of an agent session names every refused tool call (`denied`) in place of a count. The first live run showed three sessions that each tried a shell command their step does not allow; the count alone did not say which.
- The system prompt now lists the tools of the step. After that, the live rework run had no refused call.
- The `go-tdd` instructions say that the product is a library in package `app`. The first live run produced `package main` with an empty `main`.
- The root workspace's `apm.yml` was left alone. The new packages are installed in `examples/shop/` only, so the other session's results in the root did not change under it.

Not exercised live: a retry at a single step after its own gate failed, an agent error, the integrity stop, the run budget and a rejection. The runner tests cover each of them with a fake agent.
