# FGC Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Superseded contract keys.** This plan was carried out against the earlier contract shape (`checks`, `hooks`, `provides`). On 2026-12-16 the contract was reshaped to `components`, `extends` and `with`, and the engine was changed to match. The code listings below are not updated: they show the old keys and no longer compile against the current schema. The current format is in the [design spec](../specs/2026-12-16-factory-contracts-design.md).

**Goal:** Build `factory`, a Go command that reads a factory definition and the Federated Gate Contracts of installed APM packages, then resolves and runs the checks hooked into each gate.

**Architecture:** Small packages with one job each: `factory` (loops and steps), `contract` (one package's `contract.yaml`), `apm` (which packages are installed, in lockfile order), `check` (run one validator or judge), `gate` (decide what runs at a gate and compute the verdict), `cli` (commands and output). The engine never names a check; everything it runs comes from `apm_modules/<package>/contract.yaml`.

**Tech Stack:** Go 1.25, `go.yaml.in/yaml/v3`, `github.com/santhosh-tekuri/jsonschema/v6`, `github.com/bmatcuk/doublestar/v4`, `github.com/spf13/cobra`, the `claude` CLI for judges.

Spec: [`docs/superpowers/specs/2026-12-16-factory-contracts-design.md`](../specs/2026-12-16-factory-contracts-design.md)

> **Historical record. The engine is built; the code in the repository is the source of truth.** This file predates step briefs in the spec. It has no task for `internal/step` or the `factory step` command, and it collects `provides` in the gate package; the built engine resolves `provides` in `internal/step`, instructions before skills. [`PLAN.md`](../../../PLAN.md) records what was built and how it differs.

## Already built and verified (do not redo)

- `apm.yml`, `apm.lock.yaml`, `.claude/skills/spec-as-code/`: APM is set up and the package is installed.
- `schemas/contract.schema.yaml`: the contract specification.
- `packages/spec-as-code/`: skill, `contract.yaml`, four checks under `checks/`, its own Go module with passing tests.
- `specs/`: sample use cases, business rules and actors that pass all four checks.
- `docs/federated-gate-contracts.md`, `docs/diagrams/factory-apm-contract.svg`, `README.md`.

## Global Constraints

- Go module name: `software-factory-components`. Go version: 1.25.
- Dependency versions: `go.yaml.in/yaml/v3@v3.0.6`, `github.com/santhosh-tekuri/jsonschema/v6@v6.0.3`, `github.com/bmatcuk/doublestar/v4@v4.10.7`, `github.com/spf13/cobra@v1.10.2`.
- The format version string is exactly `fgc/v1alpha1`.
- Do not modify `schemas/contract.schema.yaml`, anything under `packages/spec-as-code/`, anything under `docs/`, or `README.md`.
- The engine reads packages only from `apm_modules/`. After changing a package, run `apm install`.
- Tests never run the real `claude` CLI. Use the fake `Judge` or the `exec` seam.
- Exit codes: `0` gate passed, `1` gate failed, `2` configuration or validation error.
- Every task ends with `gofmt -l . && go vet ./... && go test ./...` printing no file names and no failures. Run `gofmt -w .` after pasting code from this plan; column alignment in the listings may differ from what `gofmt` produces.
- The code in this plan was written against library APIs that were probed (`jsonschema/v6` `AddResource`/`Compile`/`Validate`, `doublestar.Glob` over `os.DirFS`, `yaml.Unmarshal`), but the listings themselves have not been compiled. Where a listing and the compiler disagree, keep the tests' intent and fix the code.
- This directory is not a git repository. Skip commits. If the user initialises git, commit once at the end of each task.
- A hook can carry `provides` (skills and instructions for the step's work), `checks` (for the step's gate), or both. This engine runs gates only: it parses `provides`, verifies that the package ships what it names, and shows it in `factory plan`. It does not load skills or instructions into an agent.
- Read `schemas/contract.schema.yaml` and `packages/spec-as-code/contract.yaml` before starting; they are the source of truth and may have moved on since this plan was written.

## File Structure

| File | Responsibility |
|---|---|
| `go.mod` | Root module |
| `factory.yaml` | This factory's loops and steps |
| `schemas/factory.schema.yaml` | Specification of `factory.yaml` |
| `schemas/schemas.go` | Embeds both schema files |
| `internal/schema/schema.go` | Validate a YAML document against a YAML JSON Schema |
| `internal/factory/factory.go` | Load `factory.yaml`, semantic checks, walk order |
| `internal/contract/contract.go` | Load `contract.yaml`, defaults, semantic checks |
| `internal/apm/apm.go` | Read `apm.lock.yaml`, locate packages, load their contracts |
| `internal/check/check.go` | Shared types: `Spec`, `Request`, `Outcome`, `Finding`, `Runner` |
| `internal/check/validator.go` | Run a validator command |
| `internal/check/judge.go` | `Judge` interface and the runner that applies a threshold |
| `internal/check/claudecli/claudecli.go` | `Judge` backed by `claude -p` |
| `internal/gate/resolve.go` | Which checks run at a gate, in what order |
| `internal/gate/run.go` | Run a plan and compute the gate verdict |
| `internal/report/report.go` | Text and JSON output |
| `internal/cli/cli.go` | Commands `validate`, `plan`, `gate`, `run` |
| `cmd/factory/main.go` | Process entry point |

---

### Task 1: Go module, schema validation, factory definition

**Files:**
- Create: `go.mod`, `factory.yaml`, `schemas/factory.schema.yaml`, `schemas/schemas.go`
- Create: `internal/schema/schema.go`, `internal/schema/schema_test.go`
- Create: `internal/factory/factory.go`, `internal/factory/factory_test.go`

**Interfaces:**
- Produces: `schemas.Contract []byte`, `schemas.Factory []byte`
- Produces: `schema.Validate(schemaYAML, docYAML []byte) error`
- Produces: `factory.Factory`, `factory.Loop`, `factory.Step`, `factory.Address{Loop, Step string}` with `String() string`
- Produces: `factory.Parse(src []byte) (*Factory, error)`, `factory.Load(path string) (*Factory, error)`, `(*Factory).Walk() []Address`, `(*Factory).Has(Address) bool`

- [ ] **Step 1: Create the module and fetch dependencies**

```bash
cd /Users/teo/software-factory-components
go mod init software-factory-components
go get go.yaml.in/yaml/v3@v3.0.6 github.com/santhosh-tekuri/jsonschema/v6@v6.0.3 github.com/bmatcuk/doublestar/v4@v4.10.7 github.com/spf13/cobra@v1.10.2
```

Expected: `go.mod` exists with `go 1.25` (or `1.25.x`) and the four requirements.

- [ ] **Step 2: Write the factory schema, the embed file and `factory.yaml`**

`schemas/factory.schema.yaml`:

```yaml
# Federated Gate Contracts (FGC): factory definition
#
# Describes factory.yaml: the loops of a software factory and the steps in
# each loop. Every step ends in a gate that contracts can hook into, so the
# pair (loop id, step id) is the address a contract's hook names.
#
# Checked by the host because a schema cannot express them:
#   1. entry names a loop defined under loops.
#   2. Step ids are unique within a loop.
#   3. A step's loop names a loop defined under loops, without cycles.

$schema: https://json-schema.org/draft/2020-12/schema
$id: urn:fgc:schema:factory:v1alpha1
title: Federated Gate Contracts factory definition
type: object
additionalProperties: false
required: [apiVersion, kind, name, entry, loops]

properties:
  apiVersion:
    const: fgc/v1alpha1
  kind:
    const: Factory
  name:
    type: string
    minLength: 1
  entry:
    description: Id of the loop the factory starts in.
    $ref: "#/$defs/id"
  loops:
    description: The factory's loops, keyed by loop id.
    type: object
    minProperties: 1
    propertyNames:
      $ref: "#/$defs/id"
    additionalProperties:
      $ref: "#/$defs/loop"

$defs:
  id:
    type: string
    pattern: "^[a-z][a-z0-9-]*$"

  loop:
    type: object
    additionalProperties: false
    required: [steps]
    properties:
      description:
        type: string
      steps:
        description: The steps of the loop, in the order they run.
        type: array
        minItems: 1
        items:
          $ref: "#/$defs/step"

  step:
    type: object
    additionalProperties: false
    required: [id]
    properties:
      id:
        $ref: "#/$defs/id"
      description:
        type: string
      loop:
        description: Id of a loop this step runs before its own gate.
        $ref: "#/$defs/id"
```

`schemas/schemas.go`:

```go
// Package schemas embeds the Federated Gate Contracts specifications.
package schemas

import _ "embed"

// Contract is the specification of a package's contract.yaml.
//
//go:embed contract.schema.yaml
var Contract []byte

// Factory is the specification of factory.yaml.
//
//go:embed factory.schema.yaml
var Factory []byte
```

`factory.yaml`:

```yaml
# The loops and steps of this software factory.
# Specification: schemas/factory.schema.yaml (fgc/v1alpha1)
apiVersion: fgc/v1alpha1
kind: Factory
name: asdlc
entry: outer

loops:
  outer:
    description: One change, from specification to production and back. Human-paced.
    steps:
      - id: specify
      - id: plan
      - id: build
        loop: inner
      - id: review
      - id: release
      - id: observe

  inner:
    description: One task, repeated by an agent until its gates pass.
    steps:
      - id: implement
      - id: verify
      - id: refine
```

- [ ] **Step 3: Write the failing schema test**

`internal/schema/schema_test.go`:

```go
package schema

import (
	"strings"
	"testing"

	"software-factory-components/schemas"
)

const contract = `apiVersion: fgc/v1alpha1
kind: Contract
package: demo
checks:
  format:
    type: validator
    artifacts: ["specs/*.md"]
    run:
      exec: [sh, -c, "true"]
hooks:
  - loop: inner
    step: verify
    checks: [format]
`

func TestValidateAcceptsAConformingDocument(t *testing.T) {
	if err := Validate(schemas.Contract, []byte(contract)); err != nil {
		t.Errorf("Validate = %v, want nil", err)
	}
}

func TestValidateNamesTheOffendingLocation(t *testing.T) {
	doc := strings.Replace(contract, "  - loop: inner\n    step: verify\n    checks: [format]\n", "  loop: inner\n", 1)

	err := Validate(schemas.Contract, []byte(doc))

	if err == nil || !strings.Contains(err.Error(), "/hooks") {
		t.Errorf("Validate = %v, want an error naming /hooks", err)
	}
}

func TestValidateRejectsTextThatIsNotYAML(t *testing.T) {
	if err := Validate(schemas.Contract, []byte("a: [unclosed")); err == nil {
		t.Error("Validate = nil for malformed YAML")
	}
}
```

- [ ] **Step 4: Run it and watch it fail**

Run: `go test ./internal/schema/`
Expected: build failure, `undefined: Validate`.

- [ ] **Step 5: Implement `schema.Validate`**

`internal/schema/schema.go`:

```go
// Package schema validates YAML documents against JSON Schemas written in YAML.
package schema

import (
	"errors"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// Validate reports whether docYAML satisfies schemaYAML. The schema must
// declare a $id. The returned error lists every violation with its location.
func Validate(schemaYAML, docYAML []byte) error {
	var schema map[string]any
	if err := yaml.Unmarshal(schemaYAML, &schema); err != nil {
		return fmt.Errorf("parsing schema: %w", err)
	}
	id, _ := schema["$id"].(string)
	if id == "" {
		return errors.New("schema has no $id")
	}

	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(id, schema); err != nil {
		return fmt.Errorf("loading schema %s: %w", id, err)
	}
	compiled, err := compiler.Compile(id)
	if err != nil {
		return fmt.Errorf("compiling schema %s: %w", id, err)
	}

	var doc any
	if err := yaml.Unmarshal(docYAML, &doc); err != nil {
		return fmt.Errorf("parsing YAML: %w", err)
	}
	return compiled.Validate(doc)
}
```

- [ ] **Step 6: Run it and watch it pass**

Run: `go test ./internal/schema/`
Expected: `ok  	software-factory-components/internal/schema`

- [ ] **Step 7: Write the failing factory tests**

`internal/factory/factory_test.go`:

```go
package factory

import (
	"strings"
	"testing"
)

const valid = `apiVersion: fgc/v1alpha1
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

func walk(f *Factory) string {
	var parts []string
	for _, a := range f.Walk() {
		parts = append(parts, a.String())
	}
	return strings.Join(parts, " ")
}

func TestWalkVisitsANestedLoopBeforeItsOwnersGate(t *testing.T) {
	f, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	want := "outer/specify inner/implement inner/verify outer/build outer/review"
	if got := walk(f); got != want {
		t.Errorf("Walk = %s\nwant   %s", got, want)
	}
}

func TestHasKnowsEveryDeclaredAddress(t *testing.T) {
	f, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !f.Has(Address{Loop: "inner", Step: "verify"}) {
		t.Error("Has(inner/verify) = false")
	}
	if f.Has(Address{Loop: "outer", Step: "verify"}) {
		t.Error("Has(outer/verify) = true; verify belongs to inner")
	}
	if f.Has(Address{Loop: "missing", Step: "verify"}) {
		t.Error("Has(missing/verify) = true")
	}
}

func TestParseRejectsInvalidFactories(t *testing.T) {
	cases := []struct {
		name    string
		old     string
		new     string
		wantErr string
	}{
		{"entry is not a loop", "entry: outer", "entry: nowhere", `entry loop "nowhere"`},
		{"step id repeated in a loop", "- id: review", "- id: specify", `step "specify" more than once`},
		{"step runs an undefined loop", "loop: inner", "loop: nowhere", `unknown loop "nowhere"`},
		{"loops reference each other", "      - id: verify\n", "      - id: verify\n        loop: outer\n", "cycle"},
		{"unknown key", "name: demo", "name: demo\nextra: 1", "extra"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(valid, tc.old) {
				t.Fatalf("fixture does not contain %q", tc.old)
			}

			_, err := Parse([]byte(strings.Replace(valid, tc.old, tc.new, 1)))

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Parse error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadTheProjectFactory(t *testing.T) {
	f, err := Load("../../factory.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := "outer/specify outer/plan inner/implement inner/verify inner/refine outer/build outer/review outer/release outer/observe"
	if got := walk(f); got != want {
		t.Errorf("Walk = %s\nwant   %s", got, want)
	}
}
```

- [ ] **Step 8: Run them and watch them fail**

Run: `go test ./internal/factory/`
Expected: build failure, `undefined: Parse`, `undefined: Factory`.

- [ ] **Step 9: Implement the factory package**

`internal/factory/factory.go`:

```go
// Package factory loads a factory definition: the loops and steps whose gates
// contracts can hook into.
package factory

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"software-factory-components/internal/schema"
	"software-factory-components/schemas"
)

// Factory is a parsed factory.yaml.
type Factory struct {
	APIVersion string          `yaml:"apiVersion"`
	Kind       string          `yaml:"kind"`
	Name       string          `yaml:"name"`
	Entry      string          `yaml:"entry"`
	Loops      map[string]Loop `yaml:"loops"`
}

// Loop is an ordered list of steps.
type Loop struct {
	Description string `yaml:"description"`
	Steps       []Step `yaml:"steps"`
}

// Step is one unit of work. Loop, when set, names a loop the step runs before
// its own gate.
type Step struct {
	ID          string `yaml:"id"`
	Description string `yaml:"description"`
	Loop        string `yaml:"loop"`
}

// Address identifies one gate: the step of a loop.
type Address struct {
	Loop string
	Step string
}

func (a Address) String() string { return a.Loop + "/" + a.Step }

// Load reads and validates a factory definition from path.
func Load(path string) (*Factory, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// Parse validates src against the factory specification and its semantic rules.
func Parse(src []byte) (*Factory, error) {
	if err := schema.Validate(schemas.Factory, src); err != nil {
		return nil, err
	}
	var f Factory
	if err := yaml.Unmarshal(src, &f); err != nil {
		return nil, err
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	return &f, nil
}

// Has reports whether the factory declares the gate at a.
func (f *Factory) Has(a Address) bool {
	loop, ok := f.Loops[a.Loop]
	if !ok {
		return false
	}
	return slices.ContainsFunc(loop.Steps, func(s Step) bool { return s.ID == a.Step })
}

// Walk returns every gate reachable from the entry loop in the order the
// factory reaches it: a step that runs a loop yields that loop's gates first,
// then its own.
func (f *Factory) Walk() []Address {
	var out []Address
	var visit func(loopID string)
	visit = func(loopID string) {
		for _, step := range f.Loops[loopID].Steps {
			if step.Loop != "" {
				visit(step.Loop)
			}
			out = append(out, Address{Loop: loopID, Step: step.ID})
		}
	}
	visit(f.Entry)
	return out
}

func (f *Factory) check() error {
	if _, ok := f.Loops[f.Entry]; !ok {
		return fmt.Errorf("entry loop %q is not defined under loops", f.Entry)
	}
	loopIDs := slices.Sorted(maps.Keys(f.Loops))
	for _, id := range loopIDs {
		seen := map[string]bool{}
		for _, step := range f.Loops[id].Steps {
			if seen[step.ID] {
				return fmt.Errorf("loop %q declares step %q more than once", id, step.ID)
			}
			seen[step.ID] = true
			if step.Loop == "" {
				continue
			}
			if _, ok := f.Loops[step.Loop]; !ok {
				return fmt.Errorf("step %s/%s runs unknown loop %q", id, step.ID, step.Loop)
			}
		}
	}

	const visiting, done = 1, 2
	state := map[string]int{}
	var visit func(id string, trail []string) error
	visit = func(id string, trail []string) error {
		trail = append(trail, id)
		switch state[id] {
		case done:
			return nil
		case visiting:
			return fmt.Errorf("loops form a cycle: %s", strings.Join(trail, " -> "))
		}
		state[id] = visiting
		for _, step := range f.Loops[id].Steps {
			if step.Loop == "" {
				continue
			}
			if err := visit(step.Loop, trail); err != nil {
				return err
			}
		}
		state[id] = done
		return nil
	}
	for _, id := range loopIDs {
		if err := visit(id, nil); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 10: Run everything**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no file names printed; `ok` for `internal/schema` and `internal/factory`.

---

### Task 2: Contract loading

**Files:**
- Create: `internal/contract/contract.go`, `internal/contract/contract_test.go`

**Interfaces:**
- Consumes: `schema.Validate`, `schemas.Contract`
- Produces: `contract.Contract{APIVersion, Kind, Package string; Checks map[string]Check; Hooks []Hook}`
- Produces: `contract.Check{Type, Description string; Artifacts []string; Run *Run; Judge *Judge}`
- Produces: `contract.Run{Exec []string; TimeoutSeconds int}`, `contract.Judge{Rubric string; Threshold *float64; Model string}` with `PassScore() float64`
- Produces: `contract.Hook{Loop, Step string; Provides *Provides; Checks []string; OnFail string}`. `Provides` is nil for a hook that only checks; `Checks` is empty and `OnFail` is `""` for a hook that only provides.
- Produces: `contract.Provides{Skills, Instructions []string}`
- Produces: constants `TypeValidator = "validator"`, `TypeJudge = "judge"`, `OnFailBlock = "block"`, `OnFailWarn = "warn"`
- Produces: `contract.Parse(src []byte) (*Contract, error)`, `contract.Load(path string) (*Contract, error)`

- [ ] **Step 1: Write the failing tests**

`internal/contract/contract_test.go`:

```go
package contract

import (
	"strings"
	"testing"
)

const valid = `apiVersion: fgc/v1alpha1
kind: Contract
package: demo
checks:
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
hooks:
  - loop: inner
    step: verify
    checks: [format]
  - loop: outer
    step: review
    checks: [wording]
    on_fail: warn
  - loop: outer
    step: specify
    provides:
      skills: [writer]
`

func TestParseReadsAHookThatOnlyProvides(t *testing.T) {
	c, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	hook := c.Hooks[2]
	if hook.Provides == nil || len(hook.Provides.Skills) != 1 || hook.Provides.Skills[0] != "writer" {
		t.Errorf("Provides = %+v, want the skill writer", hook.Provides)
	}
	if len(hook.Checks) != 0 || hook.OnFail != "" {
		t.Errorf("checks=%v on_fail=%q, want neither on a hook that only provides", hook.Checks, hook.OnFail)
	}
	if c.Hooks[0].Provides != nil {
		t.Errorf("hook 0 Provides = %+v, want nil", c.Hooks[0].Provides)
	}
}

func TestParseAppliesDefaults(t *testing.T) {
	c, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := c.Hooks[0].OnFail; got != OnFailBlock {
		t.Errorf("hook 0 on_fail = %q, want block", got)
	}
	if got := c.Hooks[1].OnFail; got != OnFailWarn {
		t.Errorf("hook 1 on_fail = %q, want warn", got)
	}
	if got := c.Checks["format"].Run.TimeoutSeconds; got != 60 {
		t.Errorf("default timeout = %d, want 60", got)
	}
	if got := c.Checks["wording"].Judge.PassScore(); got != 0.8 {
		t.Errorf("default pass score = %v, want 0.8", got)
	}
}

func TestParseKeepsAnExplicitThresholdOfZero(t *testing.T) {
	src := strings.Replace(valid, "rubric: checks/wording/rubric.md", "rubric: checks/wording/rubric.md\n      threshold: 0", 1)

	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := c.Checks["wording"].Judge.PassScore(); got != 0 {
		t.Errorf("pass score = %v, want 0", got)
	}
}

func TestParseRejectsAHookThatNamesAnUndefinedCheck(t *testing.T) {
	src := strings.Replace(valid, "checks: [format]", "checks: [format, ghost]", 1)

	_, err := Parse([]byte(src))

	if err == nil || !strings.Contains(err.Error(), `"ghost"`) {
		t.Errorf("Parse error = %v, want one naming \"ghost\"", err)
	}
}

func TestParseRejectsAContractThatBreaksTheSpecification(t *testing.T) {
	src := strings.Replace(valid, "type: validator", "type: linter", 1)

	if _, err := Parse([]byte(src)); err == nil {
		t.Error("Parse = nil error for an unknown check type")
	}
}

func TestLoadTheSpecAsCodeContract(t *testing.T) {
	c, err := Load("../../packages/spec-as-code/contract.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if c.Package != "spec-as-code" || len(c.Checks) != 4 || len(c.Hooks) != 3 {
		t.Fatalf("package=%s checks=%d hooks=%d, want spec-as-code 4 3", c.Package, len(c.Checks), len(c.Hooks))
	}
	specify := c.Hooks[0]
	if specify.Loop != "outer" || specify.Step != "specify" || specify.Provides == nil || strings.Join(specify.Provides.Skills, ",") != "spec-as-code" {
		t.Errorf("first hook = %+v, want outer/specify providing the skill spec-as-code", specify)
	}
	if got := c.Checks["use-case-template"].Run.Exec; strings.Join(got, " ") != "go run ./checks/use-case-template" {
		t.Errorf("exec = %v", got)
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/contract/`
Expected: build failure, `undefined: Parse`.

- [ ] **Step 3: Implement the contract package**

`internal/contract/contract.go`:

```go
// Package contract loads a Federated Gate Contract: the contract.yaml at the
// root of an installed package.
package contract

import (
	"fmt"
	"os"

	"go.yaml.in/yaml/v3"

	"software-factory-components/internal/schema"
	"software-factory-components/schemas"
)

// Check types and hook failure policies, as written in a contract.
const (
	TypeValidator = "validator"
	TypeJudge     = "judge"
	OnFailBlock   = "block"
	OnFailWarn    = "warn"
)

const (
	defaultTimeoutSeconds = 60
	defaultThreshold      = 0.8
)

// Contract is a parsed contract.yaml.
type Contract struct {
	APIVersion string           `yaml:"apiVersion"`
	Kind       string           `yaml:"kind"`
	Package    string           `yaml:"package"`
	Checks     map[string]Check `yaml:"checks"`
	Hooks      []Hook           `yaml:"hooks"`
}

// Check is one check a package owns. Exactly one of Run and Judge is set,
// matching Type.
type Check struct {
	Type        string   `yaml:"type"`
	Description string   `yaml:"description"`
	Artifacts   []string `yaml:"artifacts"`
	Run         *Run     `yaml:"run"`
	Judge       *Judge   `yaml:"judge"`
}

// Run says how to execute a validator.
type Run struct {
	Exec           []string `yaml:"exec"`
	TimeoutSeconds int      `yaml:"timeout_seconds"`
}

// Judge says how to run a judge.
type Judge struct {
	Rubric    string   `yaml:"rubric"`
	Threshold *float64 `yaml:"threshold"`
	Model     string   `yaml:"model"`
}

// PassScore is the lowest score at which the judge passes.
func (j Judge) PassScore() float64 {
	if j.Threshold == nil {
		return defaultThreshold
	}
	return *j.Threshold
}

// Hook extends the step at one (loop, step) address. Provides gives the
// step's work skills and instructions; Checks run at the step's gate. A hook
// carries at least one of the two.
type Hook struct {
	Loop     string    `yaml:"loop"`
	Step     string    `yaml:"step"`
	Provides *Provides `yaml:"provides"`
	Checks   []string  `yaml:"checks"`
	// OnFail applies to Checks. It is empty on a hook that only provides.
	OnFail string `yaml:"on_fail"`
}

// Provides names primitives of the package that a step's work should load.
type Provides struct {
	Skills       []string `yaml:"skills"`
	Instructions []string `yaml:"instructions"`
}

// Load reads and validates the contract at path.
func Load(path string) (*Contract, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Parse validates src against the contract specification, fills in defaults
// and checks that every hook names a check the contract defines.
func Parse(src []byte) (*Contract, error) {
	if err := schema.Validate(schemas.Contract, src); err != nil {
		return nil, err
	}
	var c Contract
	if err := yaml.Unmarshal(src, &c); err != nil {
		return nil, err
	}

	for _, check := range c.Checks {
		if check.Run != nil && check.Run.TimeoutSeconds == 0 {
			check.Run.TimeoutSeconds = defaultTimeoutSeconds
		}
	}
	for i := range c.Hooks {
		hook := &c.Hooks[i]
		if len(hook.Checks) > 0 && hook.OnFail == "" {
			hook.OnFail = OnFailBlock
		}
		for _, id := range hook.Checks {
			if _, defined := c.Checks[id]; !defined {
				return nil, fmt.Errorf("hook %d (%s/%s) names check %q, which is not defined under checks", i+1, hook.Loop, hook.Step, id)
			}
		}
	}
	return &c, nil
}
```

- [ ] **Step 4: Run everything**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no file names printed; `ok` for `internal/contract` and the earlier packages.

---

### Task 3: Package discovery from APM

**Files:**
- Create: `internal/apm/apm.go`, `internal/apm/apm_test.go`

**Interfaces:**
- Consumes: `contract.Load`, `contract.TypeJudge`
- Produces: `apm.Package{Name, Dir string; Contract *contract.Contract}`
- Produces: `apm.Discover(workspace string) ([]Package, error)`: packages that ship a contract, in `apm.lock.yaml` order

Background for the implementer: `apm install` writes `apm.lock.yaml` with an ordered `dependencies` list. Each entry has a `repo_url`; the installed package lives at `apm_modules/<repo_url>`. For a local package the `repo_url` is `_local/<name>`. Run `cat apm.lock.yaml` and `ls apm_modules/_local/spec-as-code` in the project root to see a real one.

- [ ] **Step 1: Write the failing tests**

`internal/apm/apm_test.go`:

```go
package apm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const demoContract = `apiVersion: fgc/v1alpha1
kind: Contract
package: NAME
checks:
  wording:
    type: judge
    artifacts: ["specs/*.md"]
    judge:
      rubric: checks/wording/rubric.md
hooks:
  - loop: outer
    step: review
    checks: [wording]
  - loop: outer
    step: specify
    provides:
      skills: [writer]
      instructions: [house-style]
`

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// install adds a package with a contract to the workspace's apm_modules.
func install(t *testing.T, ws, repoURL, name string) {
	t.Helper()
	dir := filepath.Join("apm_modules", repoURL)
	write(t, ws, filepath.Join(dir, "apm.yml"), "name: "+name+"\nversion: 0.1.0\n")
	write(t, ws, filepath.Join(dir, "contract.yaml"), strings.Replace(demoContract, "NAME", name, 1))
	write(t, ws, filepath.Join(dir, "checks/wording/rubric.md"), "# Rubric\n")
	write(t, ws, filepath.Join(dir, ".apm/skills/writer/SKILL.md"), "---\nname: writer\n---\n")
	write(t, ws, filepath.Join(dir, ".apm/instructions/house-style.instructions.md"), "Write plainly.\n")
}

func lock(t *testing.T, ws string, repoURLs ...string) {
	t.Helper()
	content := "lockfile_version: '1'\ndependencies:\n"
	for _, url := range repoURLs {
		content += "- repo_url: " + url + "\n  source: local\n"
	}
	write(t, ws, "apm.lock.yaml", content)
}

func TestDiscoverReturnsContractPackagesInLockfileOrder(t *testing.T) {
	ws := t.TempDir()
	install(t, ws, "_local/zeta", "zeta")
	install(t, ws, "acme/alpha", "alpha")
	write(t, ws, "apm_modules/_local/plain/apm.yml", "name: plain\n")
	lock(t, ws, "_local/zeta", "_local/plain", "acme/alpha")

	pkgs, err := Discover(ws)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	var names []string
	for _, p := range pkgs {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ","); got != "zeta,alpha" {
		t.Errorf("packages = %s, want zeta,alpha (lockfile order, plain skipped)", got)
	}
	if want := filepath.Join(ws, "apm_modules", "acme", "alpha"); pkgs[1].Dir != want {
		t.Errorf("Dir = %s, want %s", pkgs[1].Dir, want)
	}
	if pkgs[0].Contract == nil || pkgs[0].Contract.Package != "zeta" {
		t.Errorf("Contract = %+v", pkgs[0].Contract)
	}
}

func TestDiscoverErrors(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(t *testing.T, ws string)
		wantErr string
	}{
		{
			name:    "no lockfile",
			setup:   func(t *testing.T, ws string) {},
			wantErr: "apm install",
		},
		{
			name:    "locked package not installed",
			setup:   func(t *testing.T, ws string) { lock(t, ws, "_local/gone") },
			wantErr: "apm install",
		},
		{
			name: "contract names another package",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				write(t, ws, "apm_modules/_local/demo/apm.yml", "name: other\n")
				lock(t, ws, "_local/demo")
			},
			wantErr: `"other"`,
		},
		{
			name: "rubric file missing",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				if err := os.Remove(filepath.Join(ws, "apm_modules/_local/demo/checks/wording/rubric.md")); err != nil {
					t.Fatal(err)
				}
				lock(t, ws, "_local/demo")
			},
			wantErr: "rubric",
		},
		{
			name: "rubric path leaves the package",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				escaping := strings.Replace(strings.Replace(demoContract, "NAME", "demo", 1), "checks/wording/rubric.md", "../../secret.md", 1)
				write(t, ws, "apm_modules/_local/demo/contract.yaml", escaping)
				lock(t, ws, "_local/demo")
			},
			wantErr: "inside the package",
		},
		{
			name: "provided skill is not shipped",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				if err := os.Remove(filepath.Join(ws, "apm_modules/_local/demo/.apm/skills/writer/SKILL.md")); err != nil {
					t.Fatal(err)
				}
				lock(t, ws, "_local/demo")
			},
			wantErr: `skill "writer"`,
		},
		{
			name: "provided instruction is not shipped",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				if err := os.Remove(filepath.Join(ws, "apm_modules/_local/demo/.apm/instructions/house-style.instructions.md")); err != nil {
					t.Fatal(err)
				}
				lock(t, ws, "_local/demo")
			},
			wantErr: `instruction "house-style"`,
		},
		{
			name:    "lockfile entry leaves apm_modules",
			setup:   func(t *testing.T, ws string) { lock(t, ws, "../outside") },
			wantErr: "repo_url",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			tc.setup(t, ws)

			_, err := Discover(ws)

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Discover error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/apm/`
Expected: build failure, `undefined: Discover`.

- [ ] **Step 3: Implement discovery**

`internal/apm/apm.go`:

```go
// Package apm finds the Microsoft APM packages installed in a workspace and
// loads the Federated Gate Contracts they ship.
package apm

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v3"

	"software-factory-components/internal/contract"
)

const (
	lockfileName = "apm.lock.yaml"
	modulesDir   = "apm_modules"
	contractName = "contract.yaml"
	manifestName = "apm.yml"
)

// Package is an installed package that ships a contract.
type Package struct {
	// Name is the name in the package's apm.yml.
	Name string
	// Dir is the absolute or workspace-joined path of the installed package.
	Dir      string
	Contract *contract.Contract
}

type lockfile struct {
	Dependencies []struct {
		RepoURL string `yaml:"repo_url"`
	} `yaml:"dependencies"`
}

// Discover returns the installed packages that ship a contract, in the order
// apm.lock.yaml lists them. That order is what makes gate resolution
// deterministic.
func Discover(workspace string) ([]Package, error) {
	raw, err := os.ReadFile(filepath.Join(workspace, lockfileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s not found in %s: run `apm install`", lockfileName, workspace)
	}
	if err != nil {
		return nil, err
	}
	var lock lockfile
	if err := yaml.Unmarshal(raw, &lock); err != nil {
		return nil, fmt.Errorf("%s: %w", lockfileName, err)
	}

	var pkgs []Package
	for _, dep := range lock.Dependencies {
		if !filepath.IsLocal(filepath.FromSlash(dep.RepoURL)) {
			return nil, fmt.Errorf("%s: repo_url %q does not stay inside %s", lockfileName, dep.RepoURL, modulesDir)
		}
		dir := filepath.Join(workspace, modulesDir, filepath.FromSlash(dep.RepoURL))
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("package %s is locked but not installed at %s: run `apm install`", dep.RepoURL, dir)
		}

		contractPath := filepath.Join(dir, contractName)
		if _, err := os.Stat(contractPath); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		c, err := contract.Load(contractPath)
		if err != nil {
			return nil, err
		}
		name, err := packageName(dir)
		if err != nil {
			return nil, err
		}
		if c.Package != name {
			return nil, fmt.Errorf("%s: contract is for package %q but %s names the package %q", contractPath, c.Package, manifestName, name)
		}
		if err := checkRubrics(dir, c); err != nil {
			return nil, fmt.Errorf("%s: %w", contractPath, err)
		}
		if err := checkProvides(dir, c); err != nil {
			return nil, fmt.Errorf("%s: %w", contractPath, err)
		}
		pkgs = append(pkgs, Package{Name: name, Dir: dir, Contract: c})
	}
	return pkgs, nil
}

func packageName(dir string) (string, error) {
	path := filepath.Join(dir, manifestName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var manifest struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return manifest.Name, nil
}

// checkRubrics verifies that every judge's rubric is a file inside the package.
func checkRubrics(dir string, c *contract.Contract) error {
	for _, id := range slices.Sorted(maps.Keys(c.Checks)) {
		check := c.Checks[id]
		if check.Type != contract.TypeJudge {
			continue
		}
		rubric := filepath.FromSlash(check.Judge.Rubric)
		if !filepath.IsLocal(rubric) {
			return fmt.Errorf("check %q: rubric %q must be a path inside the package", id, check.Judge.Rubric)
		}
		if info, err := os.Stat(filepath.Join(dir, rubric)); err != nil || info.IsDir() {
			return fmt.Errorf("check %q: rubric file %q not found", id, check.Judge.Rubric)
		}
	}
	return nil
}

// checkProvides verifies that every skill and instruction a hook provides is
// one the package ships. A package cannot provide another package's primitives.
func checkProvides(dir string, c *contract.Contract) error {
	for i, hook := range c.Hooks {
		if hook.Provides == nil {
			continue
		}
		for _, name := range hook.Provides.Skills {
			if !shipped(dir, filepath.Join(".apm", "skills", name, "SKILL.md")) {
				return fmt.Errorf("hook %d (%s/%s) provides skill %q, which the package does not ship at .apm/skills/%s/SKILL.md", i+1, hook.Loop, hook.Step, name, name)
			}
		}
		for _, name := range hook.Provides.Instructions {
			if !shipped(dir, filepath.Join(".apm", "instructions", name+".instructions.md")) {
				return fmt.Errorf("hook %d (%s/%s) provides instruction %q, which the package does not ship at .apm/instructions/%s.instructions.md", i+1, hook.Loop, hook.Step, name, name)
			}
		}
	}
	return nil
}

// shipped reports whether rel is a regular file inside the package at dir.
func shipped(dir, rel string) bool {
	if !filepath.IsLocal(rel) {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, rel))
	return err == nil && info.Mode().IsRegular()
}
```

- [ ] **Step 4: Add a test against the real installation**

Append to `internal/apm/apm_test.go`:

```go
func TestDiscoverTheProjectInstallation(t *testing.T) {
	if _, err := os.Stat("../../apm_modules"); err != nil {
		t.Skip("apm_modules not present: run `apm install` in the project root")
	}

	pkgs, err := Discover("../..")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	if len(pkgs) != 1 || pkgs[0].Name != "spec-as-code" || len(pkgs[0].Contract.Checks) != 4 {
		t.Errorf("packages = %+v, want spec-as-code with 4 checks", pkgs)
	}
}
```

- [ ] **Step 5: Run everything**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no file names printed; `ok` for `internal/apm` and the earlier packages.

---

### Task 4: Check runners

**Files:**
- Create: `internal/check/check.go`, `internal/check/validator.go`, `internal/check/judge.go`
- Create: `internal/check/validator_test.go`, `internal/check/judge_test.go`

**Interfaces:**
- Consumes: `contract.Check`, `contract.Run`, `contract.Judge`, `(contract.Judge).PassScore()`
- Produces: `check.Spec{Package, PackageDir, ID string; Check contract.Check}`
- Produces: `check.Request{Workspace, Loop, Step string; Spec Spec; Artifacts []string}` (artifact paths relative to `Workspace`)
- Produces: `check.Outcome{Passed bool; Score *float64; Findings []Finding; Err error}`
- Produces: `check.Finding{Artifact string; Line int; Rule, Criterion, Message string}` with JSON tags
- Produces: `check.Status` and constants `StatusPass`, `StatusFail`, `StatusWarn`, `StatusSkipped`, `StatusError`
- Produces: `check.Runner` interface `Run(ctx context.Context, req Request) Outcome`
- Produces: `check.ValidatorRunner{}`, `check.JudgeRunner{Judge Judge}`
- Produces: `check.Judge` interface `Evaluate(ctx context.Context, req JudgeRequest) (JudgeVerdict, error)`, `check.JudgeRequest{Rubric string; Artifacts []Artifact; Model string}`, `check.Artifact{Path, Content string}`, `check.JudgeVerdict{Score float64; Findings []JudgeFinding}`, `check.JudgeFinding{Artifact, Criterion, Message string}`

The validator protocol is fixed by the spec: the engine runs `run.exec` with the package directory as working directory, writes one JSON request to stdin and reads one JSON verdict from stdout. Tests use `sh -c` one-liners as validators, so they need no compiler.

- [ ] **Step 1: Write the shared types**

`internal/check/check.go`:

```go
// Package check runs one check of a Federated Gate Contract: a validator
// (deterministic code) or a judge (a model scoring against a rubric).
package check

import (
	"context"

	"software-factory-components/internal/contract"
)

// Status is the result of one check at a gate.
type Status string

const (
	StatusPass    Status = "pass"
	StatusFail    Status = "fail"
	StatusWarn    Status = "warn"    // failed under a hook with on_fail: warn
	StatusSkipped Status = "skipped" // a judge not run because a blocking validator failed
	StatusError   Status = "error"   // the check itself could not produce a verdict
)

// Finding is one problem a check reports. Validators set Rule and usually
// Line; judges set Criterion.
type Finding struct {
	Artifact  string `json:"artifact,omitempty"`
	Line      int    `json:"line,omitempty"`
	Rule      string `json:"rule,omitempty"`
	Criterion string `json:"criterion,omitempty"`
	Message   string `json:"message"`
}

// Spec identifies a check and the installed package that owns it.
type Spec struct {
	Package    string
	PackageDir string
	ID         string
	Check      contract.Check
}

// Request asks a Runner to run one check at one gate.
type Request struct {
	Workspace string
	Loop      string
	Step      string
	Spec      Spec
	// Artifacts are the files the check reads, relative to Workspace.
	Artifacts []string
}

// Outcome is what a Runner returns. A non-nil Err means the check produced no
// verdict, which a gate treats as a failure.
type Outcome struct {
	Passed   bool
	Score    *float64
	Findings []Finding
	Err      error
}

// Runner runs one kind of check.
type Runner interface {
	Run(ctx context.Context, req Request) Outcome
}
```

- [ ] **Step 2: Write the failing validator tests**

`internal/check/validator_test.go`:

```go
package check

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/contract"
)

func validatorSpec(t *testing.T, timeoutSeconds int, exec ...string) Spec {
	t.Helper()
	return Spec{
		Package:    "demo",
		PackageDir: t.TempDir(),
		ID:         "format",
		Check: contract.Check{
			Type:      contract.TypeValidator,
			Artifacts: []string{"specs/*.md"},
			Run:       &contract.Run{Exec: exec, TimeoutSeconds: timeoutSeconds},
		},
	}
}

func validatorRequestFor(s Spec) Request {
	return Request{Workspace: "/ws", Loop: "inner", Step: "verify", Spec: s, Artifacts: []string{"specs/a.md"}}
}

func sh(script string) []string { return []string{"sh", "-c", script} }

func TestValidatorPasses(t *testing.T) {
	s := validatorSpec(t, 5, sh(`cat >/dev/null; echo '{"pass":true,"findings":[]}'`)...)

	out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))

	if out.Err != nil || !out.Passed {
		t.Errorf("outcome = %+v, want passed without error", out)
	}
}

func TestValidatorReturnsItsFindings(t *testing.T) {
	s := validatorSpec(t, 5, sh(`cat >/dev/null; echo '{"pass":false,"findings":[{"artifact":"specs/a.md","line":3,"rule":"missing-section","message":"Section missing."}]}'`)...)

	out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))

	if out.Err != nil || out.Passed {
		t.Fatalf("outcome = %+v, want failed without error", out)
	}
	want := Finding{Artifact: "specs/a.md", Line: 3, Rule: "missing-section", Message: "Section missing."}
	if len(out.Findings) != 1 || out.Findings[0] != want {
		t.Errorf("findings = %+v, want [%+v]", out.Findings, want)
	}
}

func TestValidatorGetsTheRequestOnStdinAndRunsInThePackageDirectory(t *testing.T) {
	// The script writes stdin to a relative path, so the file lands in the working directory.
	s := validatorSpec(t, 5, sh(`cat > request.json; echo '{"pass":true,"findings":[]}'`)...)

	out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))
	if out.Err != nil {
		t.Fatalf("Run: %v", out.Err)
	}

	raw, err := os.ReadFile(filepath.Join(s.PackageDir, "request.json"))
	if err != nil {
		t.Fatalf("validator did not run in the package directory: %v", err)
	}
	var got struct {
		Check, Package, Loop, Step, Workspace string
		Artifacts                             []string
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("request is not JSON: %v", err)
	}
	if got.Check != "format" || got.Package != "demo" || got.Loop != "inner" || got.Step != "verify" || got.Workspace != "/ws" {
		t.Errorf("request = %+v", got)
	}
	if len(got.Artifacts) != 1 || got.Artifacts[0] != "specs/a.md" {
		t.Errorf("artifacts = %v", got.Artifacts)
	}
}

func TestValidatorFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		timeout int
		exec    []string
		wantErr string
	}{
		{"non-zero exit", 5, sh(`cat >/dev/null; echo boom >&2; exit 3`), "boom"},
		{"output is not JSON", 5, sh(`cat >/dev/null; echo not-json`), "invalid verdict"},
		{"verdict without pass", 5, sh(`cat >/dev/null; echo '{}'`), "invalid verdict"},
		{"timeout", 1, []string{"sleep", "5"}, "timed out"},
		{"command not found", 5, []string{"no-such-validator-binary"}, "no-such-validator-binary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := validatorSpec(t, tc.timeout, tc.exec...)

			out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))

			if out.Err == nil || !strings.Contains(out.Err.Error(), tc.wantErr) {
				t.Errorf("Err = %v, want one containing %q", out.Err, tc.wantErr)
			}
			if out.Passed {
				t.Error("Passed = true for a validator that produced no verdict")
			}
		})
	}
}
```

- [ ] **Step 3: Run them and watch them fail**

Run: `go test ./internal/check/`
Expected: build failure, `undefined: ValidatorRunner`.

- [ ] **Step 4: Implement the validator runner**

`internal/check/validator.go`:

```go
package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ValidatorRunner runs a validator command and reads its verdict.
type ValidatorRunner struct{}

type validatorRequest struct {
	Check     string   `json:"check"`
	Package   string   `json:"package"`
	Loop      string   `json:"loop"`
	Step      string   `json:"step"`
	Workspace string   `json:"workspace"`
	Artifacts []string `json:"artifacts"`
}

// validatorVerdict uses a pointer for Pass so that a reply without the field
// is told apart from pass: false.
type validatorVerdict struct {
	Pass     *bool     `json:"pass"`
	Findings []Finding `json:"findings"`
}

// Run executes the validator in its package directory, with the request on
// stdin, and stops it when its timeout passes.
func (ValidatorRunner) Run(ctx context.Context, req Request) Outcome {
	run := req.Spec.Check.Run
	if run == nil || len(run.Exec) == 0 {
		return Outcome{Err: errors.New("validator has no run.exec")}
	}
	timeout := time.Duration(run.TimeoutSeconds) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	input, err := json.Marshal(validatorRequest{
		Check:     req.Spec.ID,
		Package:   req.Spec.Package,
		Loop:      req.Loop,
		Step:      req.Step,
		Workspace: req.Workspace,
		Artifacts: req.Artifacts,
	})
	if err != nil {
		return Outcome{Err: err}
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, run.Exec[0], run.Exec[1:]...)
	cmd.Dir = req.Spec.PackageDir
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// A killed validator may leave children holding its pipes open; do not wait on them.
	cmd.WaitDelay = time.Second

	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Outcome{Err: fmt.Errorf("validator timed out after %s", timeout)}
		}
		return Outcome{Err: fmt.Errorf("validator %s failed: %w: %s", run.Exec[0], err, strings.TrimSpace(stderr.String()))}
	}

	var verdict validatorVerdict
	if err := json.Unmarshal(stdout.Bytes(), &verdict); err != nil || verdict.Pass == nil {
		return Outcome{Err: fmt.Errorf("validator printed an invalid verdict: %q", strings.TrimSpace(stdout.String()))}
	}
	return Outcome{Passed: *verdict.Pass, Findings: verdict.Findings}
}
```

- [ ] **Step 5: Run the validator tests**

Run: `go test ./internal/check/`
Expected: `ok` (takes about two seconds because of the timeout case).

- [ ] **Step 6: Write the failing judge tests**

`internal/check/judge_test.go`:

```go
package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/contract"
)

type fakeJudge struct {
	verdict JudgeVerdict
	err     error
	got     JudgeRequest
}

func (f *fakeJudge) Evaluate(_ context.Context, req JudgeRequest) (JudgeVerdict, error) {
	f.got = req
	return f.verdict, f.err
}

// judgeRequestFor builds a package with a rubric and a workspace with one artifact.
func judgeRequestFor(t *testing.T, threshold float64) Request {
	t.Helper()
	pkgDir, ws := t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(pkgDir, "checks/wording/rubric.md"), "# Rubric\nBe clear.\n")
	mustWrite(t, filepath.Join(ws, "specs/a.md"), "# A\nThe customer pays.\n")
	return Request{
		Workspace: ws,
		Loop:      "outer",
		Step:      "review",
		Artifacts: []string{"specs/a.md"},
		Spec: Spec{
			Package:    "demo",
			PackageDir: pkgDir,
			ID:         "wording",
			Check: contract.Check{
				Type:  contract.TypeJudge,
				Judge: &contract.Judge{Rubric: "checks/wording/rubric.md", Threshold: &threshold, Model: "haiku"},
			},
		},
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestJudgePassesWhenTheScoreReachesTheThreshold(t *testing.T) {
	judge := &fakeJudge{verdict: JudgeVerdict{Score: 0.8}}

	out := JudgeRunner{Judge: judge}.Run(context.Background(), judgeRequestFor(t, 0.8))

	if out.Err != nil || !out.Passed {
		t.Fatalf("outcome = %+v, want passed", out)
	}
	if out.Score == nil || *out.Score != 0.8 {
		t.Errorf("Score = %v, want 0.8", out.Score)
	}
}

func TestJudgeFailsBelowTheThresholdAndKeepsFindings(t *testing.T) {
	judge := &fakeJudge{verdict: JudgeVerdict{
		Score:    0.79,
		Findings: []JudgeFinding{{Artifact: "specs/a.md", Criterion: "No implementation terms", Message: "Mentions an API."}},
	}}

	out := JudgeRunner{Judge: judge}.Run(context.Background(), judgeRequestFor(t, 0.8))

	if out.Err != nil || out.Passed {
		t.Fatalf("outcome = %+v, want failed without error", out)
	}
	want := Finding{Artifact: "specs/a.md", Criterion: "No implementation terms", Message: "Mentions an API."}
	if len(out.Findings) != 1 || out.Findings[0] != want {
		t.Errorf("findings = %+v, want [%+v]", out.Findings, want)
	}
}

func TestJudgeReceivesTheRubricTheArtifactsAndTheModel(t *testing.T) {
	judge := &fakeJudge{verdict: JudgeVerdict{Score: 1}}

	JudgeRunner{Judge: judge}.Run(context.Background(), judgeRequestFor(t, 0.8))

	if !strings.Contains(judge.got.Rubric, "Be clear.") {
		t.Errorf("rubric = %q", judge.got.Rubric)
	}
	if judge.got.Model != "haiku" {
		t.Errorf("model = %q, want haiku", judge.got.Model)
	}
	if len(judge.got.Artifacts) != 1 || judge.got.Artifacts[0].Path != "specs/a.md" || !strings.Contains(judge.got.Artifacts[0].Content, "The customer pays.") {
		t.Errorf("artifacts = %+v", judge.got.Artifacts)
	}
}

func TestJudgeFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		judge   *fakeJudge
		mutate  func(req *Request)
		wantErr string
	}{
		{"backend error", &fakeJudge{err: errors.New("model unavailable")}, nil, "model unavailable"},
		{"score above one", &fakeJudge{verdict: JudgeVerdict{Score: 1.5}}, nil, "between 0 and 1"},
		{"score below zero", &fakeJudge{verdict: JudgeVerdict{Score: -0.1}}, nil, "between 0 and 1"},
		{"artifact unreadable", &fakeJudge{verdict: JudgeVerdict{Score: 1}}, func(req *Request) { req.Artifacts = []string{"specs/gone.md"} }, "gone.md"},
		{"rubric unreadable", &fakeJudge{verdict: JudgeVerdict{Score: 1}}, func(req *Request) { req.Spec.Check.Judge.Rubric = "nope.md" }, "nope.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := judgeRequestFor(t, 0.8)
			if tc.mutate != nil {
				tc.mutate(&req)
			}

			out := JudgeRunner{Judge: tc.judge}.Run(context.Background(), req)

			if out.Err == nil || !strings.Contains(out.Err.Error(), tc.wantErr) {
				t.Errorf("Err = %v, want one containing %q", out.Err, tc.wantErr)
			}
			if out.Passed {
				t.Error("Passed = true without a usable verdict")
			}
		})
	}
}
```

- [ ] **Step 7: Run them and watch them fail**

Run: `go test ./internal/check/`
Expected: build failure, `undefined: JudgeRunner`, `undefined: JudgeVerdict`.

- [ ] **Step 8: Implement the judge runner**

`internal/check/judge.go`:

```go
package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Artifact is one file handed to a judge.
type Artifact struct {
	Path    string
	Content string
}

// JudgeRequest is what a Judge scores.
type JudgeRequest struct {
	Rubric    string
	Artifacts []Artifact
	// Model is the contract's judge.model; empty means the backend's default.
	Model string
}

// JudgeFinding is one problem a judge reports.
type JudgeFinding struct {
	Artifact  string `json:"artifact"`
	Criterion string `json:"criterion"`
	Message   string `json:"message"`
}

// JudgeVerdict is a judge's structured reply. Score runs from 0 to 1.
type JudgeVerdict struct {
	Score    float64        `json:"score"`
	Findings []JudgeFinding `json:"findings"`
}

// Judge scores artifacts against a rubric. Backends call a model; tests use a fake.
type Judge interface {
	Evaluate(ctx context.Context, req JudgeRequest) (JudgeVerdict, error)
}

// JudgeRunner loads a judge check's rubric and artifacts, asks the Judge for a
// verdict and applies the contract's threshold.
type JudgeRunner struct {
	Judge Judge
}

func (r JudgeRunner) Run(ctx context.Context, req Request) Outcome {
	cfg := req.Spec.Check.Judge
	if cfg == nil {
		return Outcome{Err: errors.New("judge check has no judge block")}
	}
	rubric, err := os.ReadFile(filepath.Join(req.Spec.PackageDir, filepath.FromSlash(cfg.Rubric)))
	if err != nil {
		return Outcome{Err: fmt.Errorf("reading rubric: %w", err)}
	}

	artifacts := make([]Artifact, 0, len(req.Artifacts))
	for _, path := range req.Artifacts {
		content, err := os.ReadFile(filepath.Join(req.Workspace, filepath.FromSlash(path)))
		if err != nil {
			return Outcome{Err: fmt.Errorf("reading artifact: %w", err)}
		}
		artifacts = append(artifacts, Artifact{Path: path, Content: string(content)})
	}

	verdict, err := r.Judge.Evaluate(ctx, JudgeRequest{Rubric: string(rubric), Artifacts: artifacts, Model: cfg.Model})
	if err != nil {
		return Outcome{Err: fmt.Errorf("judge failed: %w", err)}
	}
	if verdict.Score < 0 || verdict.Score > 1 {
		return Outcome{Err: fmt.Errorf("judge returned score %v; it must be between 0 and 1", verdict.Score)}
	}

	findings := make([]Finding, 0, len(verdict.Findings))
	for _, f := range verdict.Findings {
		findings = append(findings, Finding{Artifact: f.Artifact, Criterion: f.Criterion, Message: f.Message})
	}
	score := verdict.Score
	return Outcome{Passed: score >= cfg.PassScore(), Score: &score, Findings: findings}
}
```

- [ ] **Step 9: Run everything**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no file names printed; `ok` for `internal/check` and the earlier packages.

---

### Task 5: Claude CLI judge backend

**Files:**
- Create: `internal/check/claudecli/claudecli.go`, `internal/check/claudecli/claudecli_test.go`

**Interfaces:**
- Consumes: `check.Judge`, `check.JudgeRequest`, `check.JudgeVerdict`
- Produces: `claudecli.Judge{Bin string; Timeout time.Duration}` implementing `check.Judge`
- Produces: `claudecli.Prompt(req check.JudgeRequest) string`

Background for the implementer, confirmed with a live call on the installed CLI: `claude -p --output-format json --json-schema '<schema>'` reads the prompt from stdin and prints one JSON object. The fields that matter are `is_error` (bool), `result` (string) and `structured_output` (the object matching the schema). `--tools ""` disables tools; `--no-session-persistence` keeps the call out of session history. Do not use `--bare`: it disables the logged-in account.

- [ ] **Step 1: Write the failing tests**

`internal/check/claudecli/claudecli_test.go`:

```go
package claudecli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"software-factory-components/internal/check"
)

var request = check.JudgeRequest{
	Rubric:    "# Rubric\nNo implementation terms.",
	Artifacts: []check.Artifact{{Path: "specs/a.md", Content: "The customer pays."}},
}

// stub replaces the CLI and records how it was called.
type stub struct {
	out   string
	err   error
	bin   string
	args  []string
	stdin string
}

func (s *stub) judge() Judge {
	return Judge{exec: func(_ context.Context, bin string, args []string, stdin string) ([]byte, error) {
		s.bin, s.args, s.stdin = bin, args, stdin
		return []byte(s.out), s.err
	}}
}

func TestEvaluateReturnsTheStructuredVerdict(t *testing.T) {
	s := &stub{out: `{"is_error":false,"result":"ignored","structured_output":{"score":0.9,"findings":[{"artifact":"specs/a.md","criterion":"c","message":"m"}]}}`}

	verdict, err := s.judge().Evaluate(context.Background(), request)

	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if verdict.Score != 0.9 || len(verdict.Findings) != 1 || verdict.Findings[0].Message != "m" {
		t.Errorf("verdict = %+v", verdict)
	}
}

func TestEvaluateCallsTheCLIInHeadlessStructuredMode(t *testing.T) {
	s := &stub{out: `{"is_error":false,"structured_output":{"score":1,"findings":[]}}`}

	if _, err := s.judge().Evaluate(context.Background(), request); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if s.bin != "claude" {
		t.Errorf("bin = %q, want claude", s.bin)
	}
	for _, flag := range []string{"-p", "--no-session-persistence", "--json-schema", "--system-prompt"} {
		if !slices.Contains(s.args, flag) {
			t.Errorf("args lack %s: %v", flag, s.args)
		}
	}
	if i := slices.Index(s.args, "--output-format"); i < 0 || s.args[i+1] != "json" {
		t.Errorf("args lack --output-format json: %v", s.args)
	}
	if i := slices.Index(s.args, "--tools"); i < 0 || s.args[i+1] != "" {
		t.Errorf("args lack --tools \"\": %v", s.args)
	}
	if slices.Contains(s.args, "--model") {
		t.Errorf("args set --model without a model in the request: %v", s.args)
	}
	if !strings.Contains(s.stdin, "No implementation terms.") || !strings.Contains(s.stdin, "specs/a.md") || !strings.Contains(s.stdin, "The customer pays.") {
		t.Errorf("prompt lacks the rubric or the artifact:\n%s", s.stdin)
	}
}

func TestEvaluatePassesTheModelAndBinaryWhenSet(t *testing.T) {
	s := &stub{out: `{"is_error":false,"structured_output":{"score":1,"findings":[]}}`}
	judge := s.judge()
	judge.Bin = "/opt/claude"
	withModel := request
	withModel.Model = "haiku"

	if _, err := judge.Evaluate(context.Background(), withModel); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if s.bin != "/opt/claude" {
		t.Errorf("bin = %q", s.bin)
	}
	if i := slices.Index(s.args, "--model"); i < 0 || s.args[i+1] != "haiku" {
		t.Errorf("args lack --model haiku: %v", s.args)
	}
}

func TestEvaluateFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		stub    *stub
		wantErr string
	}{
		{"CLI could not run", &stub{err: errors.New("executable not found")}, "executable not found"},
		{"output is not JSON", &stub{out: "Welcome to Claude"}, "not JSON"},
		{"CLI reports an error", &stub{out: `{"is_error":true,"result":"rate limited"}`}, "rate limited"},
		{"no structured output", &stub{out: `{"is_error":false,"result":"some prose"}`}, "no structured verdict"},
		{"null structured output", &stub{out: `{"is_error":false,"structured_output":null}`}, "no structured verdict"},
		{"verdict of the wrong shape", &stub{out: `{"is_error":false,"structured_output":{"score":"high"}}`}, "verdict"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.stub.judge().Evaluate(context.Background(), request)

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/check/claudecli/`
Expected: build failure, `undefined: Judge`.

- [ ] **Step 3: Implement the backend**

`internal/check/claudecli/claudecli.go`:

```go
// Package claudecli is a check.Judge that asks the Claude Code CLI for a
// structured verdict. It uses the account the CLI is logged in with.
package claudecli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"software-factory-components/internal/check"
)

const (
	defaultBin     = "claude"
	defaultTimeout = 180 * time.Second

	systemPrompt = "You are a quality gate in a software factory. Score the artifacts strictly against the rubric. " +
		"Return only the structured verdict: a score from 0 to 1 and one finding per problem."

	verdictSchema = `{"type":"object","additionalProperties":false,"required":["score","findings"],"properties":{` +
		`"score":{"type":"number","minimum":0,"maximum":1},` +
		`"findings":{"type":"array","items":{"type":"object","additionalProperties":false,` +
		`"required":["artifact","criterion","message"],"properties":{` +
		`"artifact":{"type":"string"},"criterion":{"type":"string"},"message":{"type":"string"}}}}}}`
)

// Judge runs `claude -p` once per evaluation.
type Judge struct {
	// Bin is the CLI to run. Empty means "claude" from PATH.
	Bin string
	// Timeout limits one evaluation. Zero means 180 seconds.
	Timeout time.Duration

	// exec runs the CLI. Tests replace it; nil means run the real binary.
	exec func(ctx context.Context, bin string, args []string, stdin string) ([]byte, error)
}

// cliResult holds the fields of the CLI's JSON output that the judge reads.
type cliResult struct {
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
}

// Evaluate sends the rubric and artifacts to the model and returns its verdict.
func (j Judge) Evaluate(ctx context.Context, req check.JudgeRequest) (check.JudgeVerdict, error) {
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(j.Timeout, defaultTimeout))
	defer cancel()

	args := []string{
		"-p",
		"--tools", "",
		"--no-session-persistence",
		"--output-format", "json",
		"--system-prompt", systemPrompt,
		"--json-schema", verdictSchema,
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}

	run := j.exec
	if run == nil {
		run = runCLI
	}
	out, err := run(ctx, cmp.Or(j.Bin, defaultBin), args, Prompt(req))
	if err != nil {
		return check.JudgeVerdict{}, err
	}

	var result cliResult
	if err := json.Unmarshal(out, &result); err != nil {
		return check.JudgeVerdict{}, fmt.Errorf("claude returned output that is not JSON: %w", err)
	}
	if result.IsError {
		return check.JudgeVerdict{}, fmt.Errorf("claude reported an error: %s", result.Result)
	}
	if len(result.StructuredOutput) == 0 || string(result.StructuredOutput) == "null" {
		return check.JudgeVerdict{}, errors.New("claude returned no structured verdict")
	}
	var verdict check.JudgeVerdict
	if err := json.Unmarshal(result.StructuredOutput, &verdict); err != nil {
		return check.JudgeVerdict{}, fmt.Errorf("claude returned a verdict of the wrong shape: %w", err)
	}
	return verdict, nil
}

// Prompt lays out the rubric followed by every artifact under its path.
func Prompt(req check.JudgeRequest) string {
	var b strings.Builder
	b.WriteString("# Rubric\n\n")
	b.WriteString(strings.TrimSpace(req.Rubric))
	b.WriteString("\n\n# Artifacts\n")
	for _, a := range req.Artifacts {
		fmt.Fprintf(&b, "\n## File: %s\n\n````\n%s\n````\n", a.Path, strings.TrimRight(a.Content, "\n"))
	}
	return b.String()
}

func runCLI(ctx context.Context, bin string, args []string, stdin string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stderr = &stderr
	cmd.WaitDelay = time.Second

	out, err := cmd.Output()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s timed out", bin)
		}
		return nil, fmt.Errorf("running %s: %w: %s", bin, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
```

- [ ] **Step 4: Run everything**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no file names printed; `ok` for `internal/check/claudecli` and the earlier packages.

---

### Task 6: Gate resolution and execution

**Files:**
- Create: `internal/gate/resolve.go`, `internal/gate/resolve_test.go`
- Create: `internal/gate/run.go`, `internal/gate/run_test.go`

**Interfaces:**
- Consumes: `factory.Address`, `factory.Factory.Has`, `apm.Package`, `contract.Hook`, `contract.TypeJudge`, `contract.OnFailBlock`, `contract.OnFailWarn`, `check.Spec`, `check.Request`, `check.Outcome`, `check.Runner`, `check.Finding`, `check.Status*`
- Produces: `gate.PlannedCheck{check.Spec; OnFail string}` (embeds `check.Spec`)
- Produces: `gate.Plan{Address factory.Address; Provides []Provided; Checks []PlannedCheck}`
- Produces: `gate.Provided{Package, Kind, Name string}` with `Kind` one of `gate.KindSkill = "skill"`, `gate.KindInstruction = "instruction"`
- Produces: `gate.Resolve(addr factory.Address, pkgs []apm.Package) Plan`
- Produces: `gate.UnknownAddresses(f *factory.Factory, pkgs []apm.Package) []string`
- Produces: `gate.Runners{Validator, Judge check.Runner}`
- Produces: `gate.CheckResult{Package, Check, Type, OnFail string; Status check.Status; Score *float64; Findings []check.Finding; Error string}` with JSON tags `package`, `check`, `type`, `on_fail`, `status`, `score`, `findings`, `error`
- Produces: `gate.Result{Loop, Step, Status string; Checks []CheckResult}` with JSON tags, `(Result).Passed() bool`, constants `gate.StatusPass = "pass"`, `gate.StatusFail = "fail"`
- Produces: `gate.Run(ctx context.Context, workspace string, plan Plan, runners Runners) Result`

The rules implemented here are the heart of the pattern. From the spec:

1. Collect: packages in lockfile order, hooks in file order, checks in listed order.
2. Deduplicate per package: a check reached twice at one gate runs once, and `block` wins over `warn`.
3. Order: all validators, then all judges, each group keeping its collected order.
4. All validators run. Judges run only if no validator under a `block` hook failed or errored; otherwise they are `skipped`.
5. The gate fails if any check under a `block` hook failed or errored.
6. A check whose artifact patterns match no file fails with the finding `no artifacts matched` and is not run.

- [ ] **Step 1: Write the failing resolution tests**

`internal/gate/resolve_test.go`:

```go
package gate

import (
	"strings"
	"testing"

	"software-factory-components/internal/apm"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
)

var verify = factory.Address{Loop: "inner", Step: "verify"}

// pkg builds an installed package whose checks have the given types.
func pkg(name string, types map[string]string, hooks ...contract.Hook) apm.Package {
	checks := map[string]contract.Check{}
	for id, typ := range types {
		checks[id] = contract.Check{Type: typ, Artifacts: []string{"specs/*.md"}}
	}
	return apm.Package{Name: name, Dir: "/pkgs/" + name, Contract: &contract.Contract{Package: name, Checks: checks, Hooks: hooks}}
}

func hook(loop, step, onFail string, checks ...string) contract.Hook {
	return contract.Hook{Loop: loop, Step: step, Checks: checks, OnFail: onFail}
}

func summary(p Plan) string {
	var parts []string
	for _, c := range p.Checks {
		parts = append(parts, c.Package+"/"+c.ID+":"+c.OnFail)
	}
	return strings.Join(parts, " ")
}

func TestResolveKeepsOnlyHooksAddressedToTheGate(t *testing.T) {
	a := pkg("a", map[string]string{"v": "validator", "j": "judge"},
		hook("inner", "verify", "block", "v"),
		hook("outer", "review", "block", "j"),
	)

	plan := Resolve(verify, []apm.Package{a})

	if got := summary(plan); got != "a/v:block" {
		t.Errorf("plan = %q, want only a/v:block", got)
	}
	if plan.Checks[0].PackageDir != "/pkgs/a" || plan.Checks[0].Check.Type != "validator" {
		t.Errorf("planned check = %+v", plan.Checks[0])
	}
}

func TestResolveFollowsPackageThenHookThenCheckOrder(t *testing.T) {
	a := pkg("a", map[string]string{"v1": "validator", "v2": "validator", "v3": "validator"},
		hook("inner", "verify", "block", "v2", "v1"),
		hook("inner", "verify", "warn", "v3"),
	)
	b := pkg("b", map[string]string{"v9": "validator"}, hook("inner", "verify", "block", "v9"))

	plan := Resolve(verify, []apm.Package{b, a})

	if got, want := summary(plan), "b/v9:block a/v2:block a/v1:block a/v3:warn"; got != want {
		t.Errorf("plan = %q\nwant   %q", got, want)
	}
}

func TestResolvePutsValidatorsBeforeJudgesAcrossPackages(t *testing.T) {
	a := pkg("a", map[string]string{"j": "judge", "v": "validator"}, hook("inner", "verify", "block", "j", "v"))
	b := pkg("b", map[string]string{"j": "judge", "v": "validator"}, hook("inner", "verify", "block", "j", "v"))

	plan := Resolve(verify, []apm.Package{a, b})

	if got, want := summary(plan), "a/v:block b/v:block a/j:block b/j:block"; got != want {
		t.Errorf("plan = %q\nwant   %q", got, want)
	}
}

func TestResolveRunsACheckOncePerPackageAndBlockWins(t *testing.T) {
	a := pkg("a", map[string]string{"v": "validator"},
		hook("inner", "verify", "warn", "v"),
		hook("inner", "verify", "block", "v"),
	)
	b := pkg("b", map[string]string{"v": "validator"}, hook("inner", "verify", "warn", "v"))

	plan := Resolve(verify, []apm.Package{a, b})

	if got, want := summary(plan), "a/v:block b/v:warn"; got != want {
		t.Errorf("plan = %q, want %q (same id in another package is a different check)", got, want)
	}
}

func TestResolveAnUnhookedGateIsAnEmptyPlan(t *testing.T) {
	plan := Resolve(verify, nil)

	if plan.Address != verify || len(plan.Checks) != 0 {
		t.Errorf("plan = %+v, want the address and no checks", plan)
	}
}

func TestResolveListsWhatPackagesProvideToTheStepOnce(t *testing.T) {
	specify := factory.Address{Loop: "outer", Step: "specify"}
	a := pkg("a", map[string]string{"v": "validator"},
		contract.Hook{Loop: "outer", Step: "specify", Provides: &contract.Provides{Skills: []string{"writer"}, Instructions: []string{"style"}}},
		contract.Hook{Loop: "outer", Step: "specify", Provides: &contract.Provides{Skills: []string{"writer"}}, Checks: []string{"v"}, OnFail: "block"},
		contract.Hook{Loop: "inner", Step: "verify", Provides: &contract.Provides{Skills: []string{"elsewhere"}}},
	)

	plan := Resolve(specify, []apm.Package{a})

	var got []string
	for _, p := range plan.Provides {
		got = append(got, p.Kind+":"+p.Package+"/"+p.Name)
	}
	if want := "skill:a/writer instruction:a/style"; strings.Join(got, " ") != want {
		t.Errorf("provides = %v, want %s", got, want)
	}
	if summary(plan) != "a/v:block" {
		t.Errorf("checks = %q, want a/v:block", summary(plan))
	}
}

func TestUnknownAddressesReportsHooksThisFactoryCannotRun(t *testing.T) {
	f, err := factory.Parse([]byte("apiVersion: fgc/v1alpha1\nkind: Factory\nname: d\nentry: inner\nloops:\n  inner:\n    steps:\n      - id: verify\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := pkg("a", map[string]string{"v": "validator"},
		hook("inner", "verify", "block", "v"),
		hook("outer", "audit", "block", "v"),
	)

	warnings := UnknownAddresses(f, []apm.Package{a})

	if len(warnings) != 1 || !strings.Contains(warnings[0], "outer/audit") || !strings.Contains(warnings[0], "a") {
		t.Errorf("warnings = %q, want one naming package a and outer/audit", warnings)
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/gate/`
Expected: build failure, `undefined: Resolve`, `undefined: Plan`.

- [ ] **Step 3: Implement resolution**

`internal/gate/resolve.go`:

```go
// Package gate decides which checks run at a factory gate and computes the
// gate's verdict from their outcomes.
package gate

import (
	"fmt"
	"slices"

	"software-factory-components/internal/apm"
	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
)

// PlannedCheck is a check scheduled at a gate with the policy of its hook.
type PlannedCheck struct {
	check.Spec
	OnFail string
}

// Kinds of primitive a hook can provide to a step.
const (
	KindSkill       = "skill"
	KindInstruction = "instruction"
)

// Provided is a skill or instruction a package gives to a step's work. This
// engine reports it; loading it into an agent is the job of whatever runs the step.
type Provided struct {
	Package string
	Kind    string
	Name    string
}

// Plan lists what installed contracts attach to one step: what they provide
// to its work, and the checks hooked into its gate in the order they run.
type Plan struct {
	Address  factory.Address
	Provides []Provided
	Checks   []PlannedCheck
}

// Resolve collects the checks every installed contract hooks into addr.
//
// Order is deterministic: packages as given (lockfile order), hooks in file
// order, checks in listed order; then validators before judges. A check
// reached more than once in one package runs once, and block wins over warn.
func Resolve(addr factory.Address, pkgs []apm.Package) Plan {
	var checks []PlannedCheck
	var provides []Provided
	position := map[string]int{}
	provided := map[Provided]bool{}
	provide := func(p Provided) {
		if !provided[p] {
			provided[p] = true
			provides = append(provides, p)
		}
	}

	for _, pkg := range pkgs {
		for _, hook := range pkg.Contract.Hooks {
			if hook.Loop != addr.Loop || hook.Step != addr.Step {
				continue
			}
			if hook.Provides != nil {
				for _, name := range hook.Provides.Skills {
					provide(Provided{Package: pkg.Name, Kind: KindSkill, Name: name})
				}
				for _, name := range hook.Provides.Instructions {
					provide(Provided{Package: pkg.Name, Kind: KindInstruction, Name: name})
				}
			}
			for _, id := range hook.Checks {
				key := pkg.Name + "\x00" + id
				if at, seen := position[key]; seen {
					if hook.OnFail == contract.OnFailBlock {
						checks[at].OnFail = contract.OnFailBlock
					}
					continue
				}
				position[key] = len(checks)
				checks = append(checks, PlannedCheck{
					Spec:   check.Spec{Package: pkg.Name, PackageDir: pkg.Dir, ID: id, Check: pkg.Contract.Checks[id]},
					OnFail: hook.OnFail,
				})
			}
		}
	}

	slices.SortStableFunc(checks, func(a, b PlannedCheck) int { return rank(a) - rank(b) })
	return Plan{Address: addr, Provides: provides, Checks: checks}
}

// rank orders deterministic checks before model-scored ones.
func rank(c PlannedCheck) int {
	if c.Check.Type == contract.TypeJudge {
		return 1
	}
	return 0
}

// UnknownAddresses describes every hook that targets a gate f does not have.
// Such hooks are legal, so a package written for a richer factory still
// installs, but they never run and the user should know.
func UnknownAddresses(f *factory.Factory, pkgs []apm.Package) []string {
	var warnings []string
	for _, pkg := range pkgs {
		for i, hook := range pkg.Contract.Hooks {
			addr := factory.Address{Loop: hook.Loop, Step: hook.Step}
			if !f.Has(addr) {
				warnings = append(warnings, fmt.Sprintf("package %s: hook %d targets %s, which this factory does not have; it will never run", pkg.Name, i+1, addr))
			}
		}
	}
	return warnings
}
```

- [ ] **Step 4: Run the resolution tests**

Run: `go test ./internal/gate/`
Expected: `ok`

- [ ] **Step 5: Write the failing execution tests**

`internal/gate/run_test.go`:

```go
package gate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
)

// fakeRunner returns a canned outcome per check id and records what it ran.
type fakeRunner struct {
	outcomes map[string]check.Outcome
	requests []check.Request
}

func (f *fakeRunner) Run(_ context.Context, req check.Request) check.Outcome {
	f.requests = append(f.requests, req)
	return f.outcomes[req.Spec.ID]
}

func (f *fakeRunner) ran() string {
	var ids []string
	for _, r := range f.requests {
		ids = append(ids, r.Spec.ID)
	}
	return strings.Join(ids, ",")
}

var (
	pass = check.Outcome{Passed: true}
	fail = check.Outcome{Passed: false, Findings: []check.Finding{{Artifact: "specs/a.md", Message: "bad"}}}
)

func planned(id, typ, onFail string) PlannedCheck {
	return PlannedCheck{
		Spec:   check.Spec{Package: "demo", PackageDir: "/pkgs/demo", ID: id, Check: contract.Check{Type: typ, Artifacts: []string{"specs/*.md"}}},
		OnFail: onFail,
	}
}

// workspaceWithSpecs holds two files so artifact expansion has something to find.
func workspaceWithSpecs(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	for _, name := range []string{"specs/b.md", "specs/a.md"} {
		path := filepath.Join(ws, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func statuses(r Result) string {
	var parts []string
	for _, c := range r.Checks {
		parts = append(parts, c.Check+"="+string(c.Status))
	}
	return strings.Join(parts, " ")
}

func TestRunPassesWhenEveryCheckPasses(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": pass}}
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block"), planned("j", "judge", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Judge: judges})

	if !result.Passed() || result.Loop != "inner" || result.Step != "verify" {
		t.Errorf("result = %+v, want a pass at inner/verify", result)
	}
	if got := statuses(result); got != "v=pass j=pass" {
		t.Errorf("statuses = %s", got)
	}
}

func TestRunHandsRunnersSortedArtifactsAndTheAddress(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": pass}}
	ws := workspaceWithSpecs(t)
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block")}}

	Run(context.Background(), ws, plan, Runners{Validator: validators})

	req := validators.requests[0]
	if strings.Join(req.Artifacts, ",") != "specs/a.md,specs/b.md" {
		t.Errorf("artifacts = %v, want sorted specs/a.md, specs/b.md", req.Artifacts)
	}
	if req.Workspace != ws || req.Loop != "inner" || req.Step != "verify" || req.Spec.PackageDir != "/pkgs/demo" {
		t.Errorf("request = %+v", req)
	}
}

func TestRunABlockingValidatorFailureFailsTheGateAndSkipsJudges(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v1": fail, "v2": pass}}
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{
		planned("v1", "validator", "block"), planned("v2", "validator", "block"), planned("j", "judge", "block"),
	}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Judge: judges})

	if result.Passed() {
		t.Error("gate passed despite a blocking validator failure")
	}
	if got := statuses(result); got != "v1=fail v2=pass j=skipped" {
		t.Errorf("statuses = %s, want every validator run and the judge skipped", got)
	}
	if judges.ran() != "" {
		t.Errorf("judge runner was called for %s", judges.ran())
	}
	if len(result.Checks[0].Findings) != 1 || result.Checks[0].Findings[0].Message != "bad" {
		t.Errorf("findings = %+v", result.Checks[0].Findings)
	}
}

func TestRunAFailureUnderWarnIsReportedButDoesNotFailTheGateOrSkipJudges(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": fail}}
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "warn"), planned("j", "judge", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators, Judge: judges})

	if !result.Passed() {
		t.Error("gate failed on a warn-only failure")
	}
	if got := statuses(result); got != "v=warn j=pass" {
		t.Errorf("statuses = %s", got)
	}
}

func TestRunABlockingJudgeFailureFailsTheGate(t *testing.T) {
	score := 0.4
	judges := &fakeRunner{outcomes: map[string]check.Outcome{"j": {Passed: false, Score: &score}}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("j", "judge", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Judge: judges})

	if result.Passed() || result.Checks[0].Status != check.StatusFail {
		t.Errorf("result = %+v, want a failed gate", result)
	}
	if result.Checks[0].Score == nil || *result.Checks[0].Score != 0.4 {
		t.Errorf("score = %v, want 0.4", result.Checks[0].Score)
	}
}

func TestRunACheckThatErrorsFailsTheGate(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": {Err: errors.New("validator timed out")}}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block")}}

	result := Run(context.Background(), workspaceWithSpecs(t), plan, Runners{Validator: validators})

	if result.Passed() {
		t.Error("gate passed although a blocking check errored")
	}
	if c := result.Checks[0]; c.Status != check.StatusError || c.Error != "validator timed out" {
		t.Errorf("check = %+v, want status error with the message", c)
	}
}

func TestRunACheckWithNoArtifactsFailsWithoutRunning(t *testing.T) {
	validators := &fakeRunner{outcomes: map[string]check.Outcome{"v": pass}}
	plan := Plan{Address: verify, Checks: []PlannedCheck{planned("v", "validator", "block")}}

	result := Run(context.Background(), t.TempDir(), plan, Runners{Validator: validators})

	if result.Passed() || validators.ran() != "" {
		t.Errorf("passed=%v ran=%q, want a failure without running the validator", result.Passed(), validators.ran())
	}
	c := result.Checks[0]
	if c.Status != check.StatusFail || len(c.Findings) != 1 || !strings.Contains(c.Findings[0].Message, "no artifacts matched") {
		t.Errorf("check = %+v", c)
	}
}

func TestRunAnEmptyPlanPasses(t *testing.T) {
	result := Run(context.Background(), t.TempDir(), Plan{Address: verify}, Runners{})

	if !result.Passed() || result.Checks == nil || len(result.Checks) != 0 {
		t.Errorf("result = %+v, want a pass with an empty, non-nil check list", result)
	}
}
```

- [ ] **Step 6: Run them and watch them fail**

Run: `go test ./internal/gate/`
Expected: build failure, `undefined: Run`, `undefined: Runners`, `undefined: Result`.

- [ ] **Step 7: Implement execution**

`internal/gate/run.go`:

```go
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

// Gate verdicts.
const (
	StatusPass = "pass"
	StatusFail = "fail"
)

// Runners supplies the runner for each check type.
type Runners struct {
	Validator check.Runner
	Judge     check.Runner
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
// Every validator runs. Judges run only if no validator under a block hook
// failed or errored. The gate fails if any check under a block hook failed or
// errored; failures under warn hooks are reported only.
func Run(ctx context.Context, workspace string, plan Plan, runners Runners) Result {
	result := Result{Loop: plan.Address.Loop, Step: plan.Address.Step, Status: StatusPass, Checks: []CheckResult{}}
	validatorBlocked := false

	for _, pc := range plan.Checks {
		isJudge := pc.Check.Type == contract.TypeJudge
		cr := CheckResult{Package: pc.Package, Check: pc.ID, Type: pc.Check.Type, OnFail: pc.OnFail, Findings: []check.Finding{}}

		if isJudge && validatorBlocked {
			cr.Status = check.StatusSkipped
			result.Checks = append(result.Checks, cr)
			continue
		}

		runner := runners.Validator
		if isJudge {
			runner = runners.Judge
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
		case outcome.Passed:
			cr.Status = check.StatusPass
		default:
			cr.Status = check.StatusFail
		}

		if cr.Status != check.StatusPass {
			if pc.OnFail == contract.OnFailBlock {
				result.Status = StatusFail
				validatorBlocked = validatorBlocked || !isJudge
			} else if cr.Status == check.StatusFail {
				cr.Status = check.StatusWarn
			}
		}
		result.Checks = append(result.Checks, cr)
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
```

- [ ] **Step 8: Run everything**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no file names printed; `ok` for `internal/gate` and the earlier packages.

---

### Task 7: Report and CLI

**Files:**
- Create: `internal/report/report.go`
- Create: `internal/cli/cli.go`, `internal/cli/cli_test.go`
- Create: `cmd/factory/main.go`
- Modify: `.gitignore` (append `bin/`)

**Interfaces:**
- Consumes: everything produced by Tasks 1 to 6
- Produces: `report.Text(w io.Writer, r gate.Result)`, `report.Plan(w io.Writer, p gate.Plan)`, `report.PlanView(p gate.Plan) any`, `report.JSON(w io.Writer, v any) error`
- Produces: `cli.App{Stdout, Stderr io.Writer; Judge check.Judge}` with `Run(args []string) int`. A nil `Judge` means the Claude CLI backend.

Commands and exit codes:

| Command | Output | Exit |
|---|---|---|
| `factory validate` | `factory.yaml and N contract(s) are valid`; warnings for hooks at unknown gates go to stderr | 0, or 2 on any error |
| `factory plan` | every gate in walk order with its checks | 0, or 2 |
| `factory gate --loop L --step S` | the gate report | 0 pass, 1 fail, 2 error |
| `factory run` | a report per gate, stopping after the first failed gate | 0, 1, 2 |

Shared flags: `--workspace` (default `.`), `--factory` (default `factory.yaml`, relative to the workspace), `--json`, `--judge-timeout` (default `180s`).

- [ ] **Step 1: Write the failing CLI tests**

`internal/cli/cli_test.go`:

```go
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
checks:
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
hooks:
  - loop: inner
    step: verify
    checks: [format]
  - loop: outer
    step: review
    checks: [wording]
  - loop: outer
    step: specify
    provides:
      skills: [writer]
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
		"factory.yaml":                           factoryYAML,
		"apm.lock.yaml":                          "lockfile_version: '1'\ndependencies:\n- repo_url: _local/demo\n  source: local\n",
		"apm_modules/_local/demo/apm.yml":        "name: demo\nversion: 0.1.0\n",
		"apm_modules/_local/demo/contract.yaml":  contractYAML,
		"apm_modules/_local/demo/rubric.md":      "# Rubric\n",
		"apm_modules/_local/demo/verdict.json":   validatorVerdict,
		"apm_modules/_local/demo/.apm/skills/writer/SKILL.md": "---\nname: writer\n---\n",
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

func TestValidateWarnsAboutHooksAtGatesTheFactoryLacks(t *testing.T) {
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

func TestPlanListsEveryGateInWalkOrderWithItsChecks(t *testing.T) {
	code, stdout, _ := run(workspace(t, passing), nil, "plan")

	if code != 0 {
		t.Fatalf("code = %d\n%s", code, stdout)
	}
	want := []string{
		"outer/specify\n  provides skill demo/writer\n  no checks hooked",
		"inner/implement\n  no checks hooked",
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
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/cli/`
Expected: build failure, `undefined: App`.

- [ ] **Step 3: Implement the report package**

`internal/report/report.go`:

```go
// Package report prints gate plans and gate results for people and for machines.
package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/gate"
)

// Text prints one gate result: the verdict, then each check with its findings.
func Text(w io.Writer, r gate.Result) {
	fmt.Fprintf(w, "gate %s/%s: %s\n", r.Loop, r.Step, strings.ToUpper(r.Status))
	if len(r.Checks) == 0 {
		fmt.Fprintln(w, "  no checks hooked")
		return
	}
	for _, c := range r.Checks {
		line := fmt.Sprintf("  %-7s %s/%s (%s, %s)", c.Status, c.Package, c.Check, c.Type, c.OnFail)
		if c.Score != nil {
			line += fmt.Sprintf(" score %.2f", *c.Score)
		}
		fmt.Fprintln(w, line)
		if c.Error != "" {
			fmt.Fprintf(w, "          %s\n", c.Error)
		}
		for _, f := range c.Findings {
			fmt.Fprintf(w, "          %s\n", finding(f))
		}
	}
}

func finding(f check.Finding) string {
	var b strings.Builder
	if f.Artifact != "" {
		b.WriteString(f.Artifact)
		if f.Line > 0 {
			fmt.Fprintf(&b, ":%d", f.Line)
		}
		b.WriteString(" ")
	}
	if label := cmp.Or(f.Rule, f.Criterion); label != "" {
		fmt.Fprintf(&b, "[%s] ", label)
	}
	b.WriteString(f.Message)
	return b.String()
}

// Plan prints what is attached to one step: what packages provide to its
// work, then the checks hooked into its gate in run order.
func Plan(w io.Writer, p gate.Plan) {
	fmt.Fprintln(w, p.Address)
	for _, provided := range p.Provides {
		fmt.Fprintf(w, "  provides %s %s/%s\n", provided.Kind, provided.Package, provided.Name)
	}
	if len(p.Checks) == 0 {
		fmt.Fprintln(w, "  no checks hooked")
		return
	}
	for i, c := range p.Checks {
		fmt.Fprintf(w, "  %d. %s/%s  %s  %s  %s\n", i+1, c.Package, c.ID, c.Check.Type, c.OnFail, how(c))
	}
}

// how describes what running the check does: the validator's command or the judge's rubric.
func how(c gate.PlannedCheck) string {
	if c.Check.Type == contract.TypeJudge && c.Check.Judge != nil {
		return "rubric " + c.Check.Judge.Rubric
	}
	if c.Check.Run != nil {
		return strings.Join(c.Check.Run.Exec, " ")
	}
	return ""
}

type planCheckView struct {
	Package string `json:"package"`
	Check   string `json:"check"`
	Type    string `json:"type"`
	OnFail  string `json:"on_fail"`
	How     string `json:"how"`
}

type providedView struct {
	Package string `json:"package"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
}

type planView struct {
	Loop     string          `json:"loop"`
	Step     string          `json:"step"`
	Provides []providedView  `json:"provides"`
	Checks   []planCheckView `json:"checks"`
}

// PlanView converts a plan to the shape printed by --json.
func PlanView(p gate.Plan) any {
	view := planView{Loop: p.Address.Loop, Step: p.Address.Step, Provides: []providedView{}, Checks: []planCheckView{}}
	for _, provided := range p.Provides {
		view.Provides = append(view.Provides, providedView{Package: provided.Package, Kind: provided.Kind, Name: provided.Name})
	}
	for _, c := range p.Checks {
		view.Checks = append(view.Checks, planCheckView{Package: c.Package, Check: c.ID, Type: c.Check.Type, OnFail: c.OnFail, How: how(c)})
	}
	return view
}

// JSON prints v as indented JSON.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
```

- [ ] **Step 4: Implement the CLI**

`internal/cli/cli.go`:

```go
// Package cli implements the factory command.
package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"software-factory-components/internal/apm"
	"software-factory-components/internal/check"
	"software-factory-components/internal/check/claudecli"
	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/report"
)

// Exit codes.
const (
	exitOK         = 0
	exitGateFailed = 1
	exitError      = 2
)

var errGateFailed = errors.New("gate failed")

// App is the factory command. Judge overrides the judge backend; nil means
// the Claude CLI.
type App struct {
	Stdout io.Writer
	Stderr io.Writer
	Judge  check.Judge
}

type options struct {
	workspace    string
	factoryFile  string
	json         bool
	judgeTimeout time.Duration
}

// session is a validated workspace: its factory and its installed contracts.
type session struct {
	workspace string
	factory   *factory.Factory
	packages  []apm.Package
}

// Run executes the command line and returns the process exit code.
func (a App) Run(args []string) int {
	opts := &options{}
	root := &cobra.Command{
		Use:           "factory",
		Short:         "Run the gates of a software factory from Federated Gate Contracts",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(a.Stdout)
	root.SetErr(a.Stderr)
	root.SetArgs(args)

	flags := root.PersistentFlags()
	flags.StringVar(&opts.workspace, "workspace", ".", "project root holding factory.yaml and apm.lock.yaml")
	flags.StringVar(&opts.factoryFile, "factory", "factory.yaml", "factory definition, relative to the workspace")
	flags.BoolVar(&opts.json, "json", false, "print machine-readable JSON")
	flags.DurationVar(&opts.judgeTimeout, "judge-timeout", 180*time.Second, "time limit for one judge call")

	root.AddCommand(a.validateCmd(opts), a.planCmd(opts), a.gateCmd(opts), a.runCmd(opts))

	err := root.Execute()
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, errGateFailed):
		return exitGateFailed
	default:
		fmt.Fprintln(a.Stderr, "error:", err)
		return exitError
	}
}

func load(opts *options) (*session, error) {
	workspace, err := filepath.Abs(opts.workspace)
	if err != nil {
		return nil, err
	}
	f, err := factory.Load(filepath.Join(workspace, opts.factoryFile))
	if err != nil {
		return nil, err
	}
	pkgs, err := apm.Discover(workspace)
	if err != nil {
		return nil, err
	}
	return &session{workspace: workspace, factory: f, packages: pkgs}, nil
}

func (a App) runners(opts *options) gate.Runners {
	judge := a.Judge
	if judge == nil {
		judge = claudecli.Judge{Timeout: opts.judgeTimeout}
	}
	return gate.Runners{Validator: check.ValidatorRunner{}, Judge: check.JudgeRunner{Judge: judge}}
}

func (a App) validateCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check factory.yaml and every installed contract",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			for _, warning := range gate.UnknownAddresses(s.factory, s.packages) {
				fmt.Fprintln(a.Stderr, "warning:", warning)
			}
			fmt.Fprintf(a.Stdout, "%s and %d contract(s) are valid\n", opts.factoryFile, len(s.packages))
			return nil
		},
	}
}

func (a App) planCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "plan",
		Short: "Show which checks would run at every gate, without running them",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			views := []any{}
			for _, addr := range s.factory.Walk() {
				plan := gate.Resolve(addr, s.packages)
				if opts.json {
					views = append(views, report.PlanView(plan))
					continue
				}
				report.Plan(a.Stdout, plan)
			}
			if opts.json {
				return report.JSON(a.Stdout, views)
			}
			return nil
		},
	}
}

func (a App) gateCmd(opts *options) *cobra.Command {
	var addr factory.Address
	cmd := &cobra.Command{
		Use:   "gate",
		Short: "Run the checks hooked into one gate",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			if !s.factory.Has(addr) {
				return fmt.Errorf("this factory has no gate %s", addr)
			}
			result := gate.Run(cmd.Context(), s.workspace, gate.Resolve(addr, s.packages), a.runners(opts))
			if opts.json {
				if err := report.JSON(a.Stdout, result); err != nil {
					return err
				}
			} else {
				report.Text(a.Stdout, result)
			}
			if !result.Passed() {
				return errGateFailed
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&addr.Loop, "loop", "", "loop id of the gate")
	cmd.Flags().StringVar(&addr.Step, "step", "", "step id of the gate")
	_ = cmd.MarkFlagRequired("loop")
	_ = cmd.MarkFlagRequired("step")
	return cmd
}

func (a App) runCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Run every gate in factory order, stopping after the first that fails",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			runners := a.runners(opts)
			results := []gate.Result{}
			failed := false
			for _, addr := range s.factory.Walk() {
				result := gate.Run(cmd.Context(), s.workspace, gate.Resolve(addr, s.packages), runners)
				results = append(results, result)
				if !opts.json {
					report.Text(a.Stdout, result)
				}
				if !result.Passed() {
					failed = true
					break
				}
			}
			if opts.json {
				if err := report.JSON(a.Stdout, results); err != nil {
					return err
				}
			}
			if failed {
				return errGateFailed
			}
			return nil
		},
	}
}
```

`cmd/factory/main.go`:

```go
// Command factory runs the gates of a software factory from the Federated
// Gate Contracts of its installed packages.
package main

import (
	"os"

	"software-factory-components/internal/cli"
)

func main() {
	os.Exit(cli.App{Stdout: os.Stdout, Stderr: os.Stderr}.Run(os.Args[1:]))
}
```

- [ ] **Step 5: Run the CLI tests**

Run: `go test ./internal/cli/`
Expected: `ok`. If `TestPlanListsEveryGateInWalkOrderWithItsChecks` fails on spacing, compare against `report.Plan`'s format string (two spaces between columns) and fix the code, not the test.

- [ ] **Step 6: Ignore the build output and run everything**

Append this line to `.gitignore`:

```
bin/
```

Run: `gofmt -l . && go vet ./... && go test ./... && go build -o bin/factory ./cmd/factory && ./bin/factory --help`
Expected: no file names printed; `ok` for every package; the help text lists `gate`, `plan`, `run` and `validate`.

---

### Task 8: Smoke run with the real package

No new code. This task proves the engine against the real `spec-as-code` package installed by APM. Steps 5 and 6 make live model calls through the `claude` CLI and use the logged-in account.

**Files:** none created. A scratch copy of the workspace is made under `$TMPDIR` and deleted.

- [ ] **Step 1: Make sure the installed package is current**

```bash
cd /Users/teo/software-factory-components
apm install
(cd packages/spec-as-code && go test ./...)
```

Expected: `Installed 1 APM dependency`; four `ok` lines.

- [ ] **Step 2: Validate**

Run: `./bin/factory validate; echo "exit=$?"`

Expected:

```
factory.yaml and 1 contract(s) are valid
exit=0
```

- [ ] **Step 3: Plan**

Run: `./bin/factory plan`

Expected, exactly:

```
outer/specify
  provides skill spec-as-code/spec-as-code
  1. spec-as-code/use-case-template  validator  block  go run ./checks/use-case-template
  2. spec-as-code/rule-references  validator  block  go run ./checks/rule-references
outer/plan
  no checks hooked
inner/implement
  no checks hooked
inner/verify
  1. spec-as-code/use-case-template  validator  block  go run ./checks/use-case-template
  2. spec-as-code/rule-references  validator  block  go run ./checks/rule-references
inner/refine
  no checks hooked
outer/build
  no checks hooked
outer/review
  1. spec-as-code/business-wording  judge  block  rubric checks/business-wording/rubric.md
  2. spec-as-code/actor-consistency  judge  block  rubric checks/actor-consistency/rubric.md
outer/release
  no checks hooked
outer/observe
  no checks hooked
```

- [ ] **Step 4: Run the deterministic gate on good and on broken specs**

```bash
./bin/factory gate --loop inner --step verify; echo "exit=$?"
```

Expected:

```
gate inner/verify: PASS
  pass    spec-as-code/use-case-template (validator, block)
  pass    spec-as-code/rule-references (validator, block)
exit=0
```

Then break a copy of the workspace and run the same gate there:

```bash
BROKEN="$(mktemp -d)"
cp -R factory.yaml apm.lock.yaml apm_modules specs "$BROKEN/"
python3 - "$BROKEN/specs/use-cases/UC-002-cancel-order.md" <<'EOF'
import sys, pathlib
p = pathlib.Path(sys.argv[1]); t = p.read_text()
t = t.replace("primary_actor: customer\n", "").replace("- BR-002", "- BR-002\n- BR-007")
p.write_text(t)
EOF
./bin/factory gate --loop inner --step verify --workspace "$BROKEN"; echo "exit=$?"
rm -rf "$BROKEN"
```

Expected: `gate inner/verify: FAIL`, a `primary-actor-missing` finding under `use-case-template`, an `unknown-rule` finding naming `BR-007` under `rule-references`, and `exit=1`.

- [ ] **Step 5: Run the judge gate (live model calls)**

Run: `./bin/factory gate --loop outer --step review; echo "exit=$?"`

Expected: two `judge` lines, each with a `score`. During design, with the `haiku` model, the sample specs scored 0.93 for `business-wording` and 1.00 for `actor-consistency`. Scores vary between runs and models; a score under 0.80 fails the gate with exit 1 and prints the judge's findings. That is correct behaviour, not a bug: read the findings and decide whether the spec or the rubric should change.

- [ ] **Step 6: Run the whole factory**

Run: `./bin/factory run; echo "exit=$?"`

Expected: nine gate reports in the order printed by `plan`, six of them `no checks hooked`, and `exit=0` when both judges pass. The two validators run twice, at `outer/specify` and at `inner/verify`.

If the contract on disk hooks different gates than Step 3 shows, the contract is the source of truth: the output must match the contract, not this page.

- [ ] **Step 7: Final check**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no file names printed; every package `ok`.

---

## Spec coverage

| Spec section | Task |
|---|---|
| `factory.yaml`, its schema and walk order | 1 |
| `contract.yaml` loading, defaults, semantic rules | 2 |
| Package discovery in lockfile order; rubric inside package | 3 |
| Validator protocol; fail-closed for crashes, timeouts, bad verdicts | 4 |
| Judge interface, threshold, fail-closed for bad replies | 4, 5 |
| Claude CLI backend | 5 |
| Collect, deduplicate, order, skip judges, verdict, no-artifacts rule | 6 |
| Hooks at unknown gates are warnings | 6, 7 |
| `provides` on a hook: parsed, verified as shipped by the package, shown in `plan` (not loaded into an agent) | 2, 3, 6, 7 |
| CLI commands, flags, exit codes, statuses | 7 |
| End-to-end with the real package | 8 |
| Contract schema, `spec-as-code` package, APM setup | already built |

Out of scope, as in the spec: running step work, loop iteration, pre-step hooks, parallel checks, verdict caching, built-in validators, a second judge backend, and the planned extension that lets hooks provide skills and instructions to a step.

