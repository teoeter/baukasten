# Federated Gate Contracts (FGC): design

Date: 2026-12-16
Status: approved in conversation, awaiting written review. Skills and instructions for a step's work were added to the format on 2026-12-16 after that approval and are not yet reviewed. On the same day the contract was reshaped from `checks` and `hooks` (with `provides`) to `components` and `extends` (with `with`); the engine implements the new shape. The fixes from the code review of 2026-12-16 are in this file (`requires`, `on_empty`, artifact matching, where warnings appear, the harness handover); the engine does not implement them yet.
Pattern and format: [`docs/federated-gate-contracts.md`](../../federated-gate-contracts.md)
Diagram: [`docs/diagrams/factory-apm-contract.svg`](../../diagrams/factory-apm-contract.svg)

## Name

The architecture pattern and the file format are both called **Federated Gate Contracts (FGC)**. The format's version identifier is `fgc/v1alpha1`. "Federated" means that no central place lists what a step loads or what its gate checks: both are the union of what every installed package's contract addresses to that step.

The name keeps "Gate" although a package can now extend the step as well as its gate. The gate remains the point where a package's contribution is enforced.

## Problem

In an enterprise, one team runs the software factory and many other teams own knowledge it has to apply. Those teams can already publish that knowledge as packages of agentic primitives, such as skills. An installed skill is passive, though. To make another team's package act at a given point in the loop, the agent has to choose to call the skill, or the knowledge has to stay in context for every step, or the factory team has to write harness code that loads the skill at the right gate. The first is unreliable, the second is wasteful and still unreliable, and the third means a factory change for every new package. A package has no way to declare where in the loop it applies.

The consequence is that every feature of a factory is built into that factory. An enterprise that wants many teams to contribute to its factories, and many factories to share the same contributions, needs the features to be modules.

## Goal

Let an enterprise build a modular software factory: one team predefines the factory's loops and steps, and every feature the factory has is added by an installed package. Teams ship reusable agentic packages that extend a software factory they do not own, without a change to that factory.

A software factory runs an agentic SDLC as loops of steps. Every step ends in a gate. The loop and step ids are the addresses the factory publishes. The factory itself knows no skills and no checks. Each installed Microsoft APM package may ship a `contract.yaml` that extends any step of the factory with the package's components. A package extends a step at both ends:

- **Into the step:** skills and instructions from the package, loaded for the agent that does the step's work.
- **Out of the step:** the package's own checks, attached to the step's gate as deterministic validators or as LLM judges.

Packages extend the steps that exist. They do not add, remove or reorder steps or loops; the factory's shape stays with the team that operates it.

This first version builds:

1. APM added to the project.
2. A YAML specification (JSON Schema) for `contract.yaml` and for `factory.yaml`.
3. A Go engine that resolves what each step loads and resolves and runs gates.
4. One APM package, `spec-as-code`, with a skill, a contract and four example checks.

## Decisions already made

| Topic | Decision |
|---|---|
| Engine language | Go |
| Contract shape | `components` defined once, each with a `type`: `skill`, `instruction`, `validator` or `judge`; `extends` is a separate list of objects, each extending one loop and step `with` a list of component ids |
| Where a component acts | Decided by its type, not by the entry that names it: a skill or an instruction is loaded for the step's work, a validator or a judge runs at the step's gate. One entry may mix both kinds |
| Combining packages | Additive. A step gets the union of what installed packages give it and check. No package overrides or removes another's contribution |
| Scope of a skill or an instruction | The addressed step only, loaded into that step's context. An address is exact and does not reach into a loop the step runs |
| Who may extend a step | Any installed package. The installed set is the allow-list |
| What a step must have | Nothing by default. A step in `factory.yaml` can name packages under `requires`; each must contribute a blocking check to that step's gate |
| Empty artifact set | Decided per entry of `extends` by `on_empty`: `fail` (default) or `skip` |
| Judge backend | Claude Code CLI (`claude -p`), behind an interface |
| Scope | The engine resolves what a step loads and runs its gate. The step's own work (an agent writing specs or code) is not run by the engine |
| Example checks | Four: two validators at `outer/specify` and `inner/verify`, two judges at `outer/review` |
| Example skill | The `spec-as-code` skill, given to `outer/specify` |

## Prior art

No existing tool combines these pieces. Warp Factories has `factory.yaml` and scorers, but scorers belong to the factory and grade finished runs. Microsoft ACS has YAML contracts with deterministic and judge controls, but it hooks agent runtime events, not SDLC steps. APM has hooks and lifecycle scripts, but they fire in the agent harness or at install time. Skill evaluators test the skill, not the artifacts a skill produces. What FGC adds over all of these is the combination: packages from a package manager, contributing both validators and judges, addressed to SDLC loop steps of a factory they do not own. It builds on enterprise-ready technology instead of new infrastructure: Microsoft APM distributes, versions and locks the packages, and an organisation's APM policy controls which packages a team can install.

## Concepts

- **Factory:** a set of named loops, one of which is the entry loop.
- **Loop:** an ordered list of steps. A step may name another loop that it runs (this is how `build` contains the inner loop).
- **Step:** a unit of work that produces artifacts. It ends in a gate. A step has no skills or instructions of its own.
- **Gate:** the point after a step where checks run. A gate has no checks of its own.
- **Component:** one thing a package contributes to a step, defined in its contract with a type: a skill, an instruction, a validator or a judge.
- **Skill, instruction:** guidance for a step's work. These are the agentic primitives an APM package ships under `.apm/`.
- **Check:** a validator or a judge, defined in a package's contract.
- **Extension:** an entry of `extends` in a contract. It extends the step at one `(loop, step)` address `with` a list of components: the skills and instructions among them go to the step's work, the checks to the step's gate.
- **Step brief:** the resolved skills and instructions for one step, in order, with their content. The engine produces it; whatever launches the step's agent loads it.
- **Contract:** the `contract.yaml` at the root of an APM package.

## Project layout

```
apm.yml                       consumer manifest; depends on ./packages/spec-as-code
apm.lock.yaml                 written by apm install; committed
factory.yaml                  loops and steps of this factory
go.mod                        module software-factory-components
schemas/
  contract.schema.yaml        the contract specification
  factory.schema.yaml         the factory specification
  schemas.go                  embeds both files for the engine
cmd/factory/                  CLI entry point (cobra)
internal/
  schema/                     validate a YAML file against an embedded schema
  factory/                    load and validate factory.yaml; step walk order
  contract/                   load and validate contract.yaml
  apm/                        read apm.lock.yaml; locate installed packages
  step/                       resolve the skills and instructions of a step; build the step brief
  gate/                       resolve the checks of a step; order and run them
  check/                      validator runner, judge runner, Judge interface
  check/claudecli/            Judge backend that shells out to claude -p
  report/                     text and JSON output
  cli/                        the commands behind cmd/factory
packages/spec-as-code/
  apm.yml
  contract.yaml
  go.mod                      nested module so validators are self-contained
  checks/                     one folder per check id
    use-case-template/main.go       validator
    rule-references/main.go         validator
    business-wording/rubric.md      judge
    actor-consistency/rubric.md     judge
  internal/specdoc/           shared Markdown and front-matter parsing
  internal/protocol/          the validator stdin/stdout protocol
  .apm/skills/spec-as-code/
    SKILL.md
    templates/use-case.md, business-rule.md, actor.md
specs/
  use-cases/UC-001-place-order.md, UC-002-cancel-order.md
  business-rules/BR-001-minimum-order-value.md, BR-002-payment-before-dispatch.md,
                 BR-003-cancellation-before-dispatch.md
  actors/customer.md, payment-provider.md
docs/diagrams/factory-apm-contract.svg
```

## factory.yaml

```yaml
apiVersion: fgc/v1alpha1
kind: Factory
name: asdlc
entry: outer
loops:
  outer:
    steps:
      - id: specify
      - id: plan
      - id: build
        loop: inner
      - id: review
      - id: release
      - id: observe
  inner:
    steps:
      - id: implement
      - id: verify
      - id: refine
```

Rules, enforced by `schemas/factory.schema.yaml` plus semantic validation:

- `loops` is a map keyed by loop id. Step ids are unique within a loop. Ids match `^[a-z][a-z0-9-]*$`.
- `entry` names an existing loop.
- A step's `loop` names an existing loop. Loop references must not form a cycle.
- A step may carry `requires`, a list of unique package names (see below).
- Unknown keys are rejected.

Walk order for `factory run` is depth-first: a step that names a loop runs that loop's steps first, then its own gate. For the file above: `outer/specify`, `outer/plan`, `inner/implement`, `inner/verify`, `inner/refine`, `outer/build`, `outer/review`, `outer/release`, `outer/observe`. Each loop is walked once, because the engine does no step work and so has nothing to iterate on.

### Required packages

A gate that no installed package attaches a check to passes. That is right for a step nobody extends. It is wrong for a step the factory relies on: when a package is removed from `apm.yml`, or its contract names a step this factory does not have, the gate passes with nothing checked. A step can therefore name the packages it relies on:

```yaml
      - id: review
        requires: [spec-as-code]
```

Each package under `requires` must contribute at least one check under `on_fail: block` to that step's gate. It does not when the package is not installed, ships no contract, attaches no check to this address, or attaches its checks only under `warn`. Each of these is a configuration error: `factory validate` reports it, and no command runs a gate until it is fixed.

The factory still knows no checks. It names packages, and each package decides what it checks.

`requires` was added to this design after the code review of 2026-12-16. It is not yet in `schemas/factory.schema.yaml`, in this repository's `factory.yaml` or in the engine.

## contract.yaml

```yaml
apiVersion: fgc/v1alpha1
kind: Contract
package: spec-as-code

components:
  spec-as-code:
    type: skill
    description: How to write use cases, business rules and actors as files.

  use-case-template:
    type: validator
    description: Every use case follows the template.
    artifacts: ["specs/use-cases/*.md"]
    run:
      exec: [go, run, ./checks/use-case-template]

  rule-references:
    type: validator
    description: Every business rule a use case cites is defined exactly once.
    artifacts: ["specs/use-cases/*.md", "specs/business-rules/*.md"]
    run:
      exec: [go, run, ./checks/rule-references]

  business-wording:
    type: judge
    description: Specs are written in business language, free of implementation terms.
    artifacts: ["specs/**/*.md"]
    judge:
      rubric: checks/business-wording/rubric.md
      threshold: 0.8

  actor-consistency:
    type: judge
    description: Actors are defined once and named the same way everywhere.
    artifacts: ["specs/**/*.md"]
    judge:
      rubric: checks/actor-consistency/rubric.md
      threshold: 0.8

extends:
  - loop: outer
    step: specify
    with: [spec-as-code, use-case-template, rule-references]
    on_fail: block

  - loop: inner
    step: verify
    with: [use-case-template, rule-references]
    on_fail: block
    on_empty: skip

  - loop: outer
    step: review
    with: [business-wording, actor-consistency]
    on_fail: block
```

The first entry extends `outer/specify` at both ends: the agent that writes the specs gets the skill, and the step's gate checks what it wrote. The other two entries only add checks. At `inner/verify` a change that touches no specs has nothing to check, so that entry skips an empty artifact set; at `outer/specify`, the step that must write the specs, an empty set fails.

### Specification (`schemas/contract.schema.yaml`)

JSON Schema draft 2020-12, written in YAML. Unknown keys are rejected at every level. The file exists. The `spec-as-code` contract and the contracts embedded in the README, the pattern reference and this file validate against it. The valid and malformed variants it was tried against are not committed as fixtures yet, so that testing cannot be repeated from the repository.

| Field | Type | Rule |
|---|---|---|
| `apiVersion` | string | must be `fgc/v1alpha1` |
| `kind` | string | must be `Contract` |
| `package` | string | must equal `name` in the package's `apm.yml` |
| `components` | map | at least one entry; keys match `^[a-z0-9][a-z0-9._-]*$` |
| `components.<id>.type` | enum | `skill`, `instruction`, `validator` or `judge` |
| `components.<id>.description` | string | optional |
| `components.<id>` of type `skill` | | `<id>` is `.apm/skills/<id>/SKILL.md` in the package; `artifacts`, `run` and `judge` are forbidden |
| `components.<id>` of type `instruction` | | `<id>` is `.apm/instructions/<id>.instructions.md` in the package; `artifacts`, `run` and `judge` are forbidden |
| `components.<id>.artifacts` | list of globs | required for a validator and a judge; at least one; relative to the workspace root; `**` supported; not absolute and no `..` segment |
| `components.<id>.run.exec` | list of strings | required when `type: validator`, forbidden otherwise |
| `components.<id>.run.timeout_seconds` | integer | optional, default 60 |
| `components.<id>.judge.rubric` | path | required when `type: judge`, forbidden otherwise; relative to the package root |
| `components.<id>.judge.threshold` | number 0..1 | optional, default 0.8 |
| `components.<id>.judge.model` | string | optional; passed to the backend |
| `extends` | list of objects | at least one; several entries may address the same step |
| `extends[].loop`, `extends[].step` | string | the address of the step the entry extends |
| `extends[].with` | list of component ids | at least one, unique; each must be defined under `components` |
| `extends[].on_fail` | enum | `block` (default) or `warn`; allowed only when `with` names a validator or a judge |
| `extends[].on_empty` | enum | `fail` (default) or `skip`: what the gate does with a check whose artifact set is empty; allowed only when `with` names a validator or a judge |

A component id is the name of the skill or instruction it stands for, so ids follow the pattern APM names allow. One map holds all four types: a skill and a check of one package cannot share an id.

Rules the schema cannot express, checked by the engine. The first five make a contract invalid. They are the list in the header of `schemas/contract.schema.yaml`, which is the canonical one.

- Every id in `extends[].with` is defined in `components`.
- `package` equals `name` in the package's `apm.yml`.
- `judge.rubric` points to a file inside the package.
- Every skill and instruction under `components` resolves to a file in the package, whether or not an entry names it, so a step never starts with a missing skill or instruction.
- `on_fail` and `on_empty` appear only on an entry whose `with` names at least one validator or judge. The schema cannot see the type behind an id, so the engine checks this.

An invalid contract is a configuration error for the whole factory: every command exits with `2`, and no gate runs until the contract is fixed or the package is removed. A gate that ran without one package's checks would not be the gate the installation defines.

Two more cases are warnings, not errors:

- An entry of `extends` whose `(loop, step)` does not exist in this factory is skipped, so a package written for a richer factory still installs.
- An entry that gives skills or instructions to a step that runs another loop has them skipped, because such a step does no work of its own. Its checks still run at that step's gate.

Every command that resolves contracts (`validate`, `plan`, `step`, `gate`, `run`) prints these warnings, in its text output and in its `--json` output. They are not shown by `factory validate` alone, because a skipped entry that carried a `block` check is a check the package meant to enforce and this factory does not. If the factory relies on that package at one of its own steps, `requires` on that step turns the gap into an error.

## Package discovery

1. Read `apm.lock.yaml`. Its `dependencies` list is ordered; that order is the package order.
2. For each entry, the package directory is `apm_modules/<repo_url>`. For a local package, `repo_url` is `_local/<name>`.
3. If `<dir>/contract.yaml` exists, load it. Packages without one are ignored.
4. A missing package directory is a configuration error that tells the user to run `apm install`.

Verified on APM 0.27.0 with a local path dependency: the whole package, including a root `contract.yaml`, is copied to `apm_modules/_local/<name>/`. The mapping for remote packages follows the same rule but has not been exercised; discovery lives in one function so it can be corrected in one place.

`contract.yaml` is found by convention. The package's `apm.yml` needs no extra keys.

## What a step loads

For a step at `(loop, step)`, before its work starts:

1. **Collect.** Walk packages in lockfile order. Within a package, walk `extends` in file order and keep the entries matching the address. Within an entry, take the skills and instructions in `with` in listed order and leave the validators and judges to the gate.
2. **Deduplicate.** A skill or an instruction reached twice in the same package at the same step is kept once, at its first position. Components of different packages never collide, because each is identified by package and id.
3. **Build the step brief.** Instructions first, then skills, each list in collected order. Every entry carries the package, the name, the path and the file's content (`SKILL.md` for a skill).

Rules:

- **Own components only.** An id resolves inside the package that ships the contract. A package cannot contribute another package's skill or instruction.
- **Additive.** The brief is the union across packages. There is no override, no priority and no way to remove another package's entry. Order is the only thing lockfile position decides.
- **Scoped.** A brief is for one step. A skill or an instruction is in a step's brief only if an entry addressed to that step names it.
- **Exact address.** An entry on `outer/build` does not reach `inner/implement`. A step that runs a loop has no work of its own, so skills and instructions addressed to it are skipped with a warning. Checks in the same entry still run at that step's gate.
- **Fail closed.** A skill or an instruction without a file is a configuration error found by `factory validate`, not a warning at run time.

The engine resolves and prints the brief. It does not launch the agent. The harness that runs the step loads the brief: each instruction's text and each skill's `SKILL.md` go into the agent's context, and the skill's directory stays readable at the given path for its other files. Once a harness does that, the workarounds named in the Problem section are closed: no agent has to choose to call the skill, the knowledge is not in context during other steps, and the factory team writes no per-package loading code. The loading code is written once, for the harness.

### What the harness does

The harness is whatever launches the agent for a step. It is not part of this repository. The engine's side of the handover is two commands:

1. Before the step: `factory step --loop <id> --step <id> --json`. The harness puts each instruction and each skill's `SKILL.md` into the agent's context.
2. After the step: `factory gate --loop <id> --step <id> --json`. Exit code `0` lets the factory move on. Exit code `1` means the gate failed: the harness gives the findings back to the agent and runs the step again, or stops. Exit code `2` means the factory is misconfigured, and the step should not have started.

Until a harness does this, a skill or an instruction in a contract has no effect at run time: APM still deploys the skill harness-wide, and the agent uses it only if it chooses to. The gates do not need a harness, because `factory gate` and `factory run` can be called from any script or CI job.

Step brief, `factory step --loop outer --step specify --json`:

```json
{
  "loop": "outer",
  "step": "specify",
  "instructions": [],
  "skills": [
    {
      "package": "spec-as-code",
      "name": "spec-as-code",
      "path": "apm_modules/_local/spec-as-code/.apm/skills/spec-as-code",
      "content": "---\nname: spec-as-code\n…"
    }
  ]
}
```

An instruction entry has the same four fields; its `path` is the `.instructions.md` file.

## Gate resolution and execution

For a gate at `(loop, step)`:

1. **Collect.** Walk packages in lockfile order. Within a package, walk `extends` in file order and keep the entries matching the address. Within an entry, take the validators and judges in `with` in listed order.
2. **Deduplicate.** A check reached twice in the same package at the same gate runs once. `block` wins over `warn`, and `on_empty: fail` wins over `skip`.
3. **Order.** Stable partition: all validators first, then all judges.
4. **Match artifacts.** Each check's artifact set is resolved (see Artifact matching). A check with an empty set does not run: it fails, or it is skipped when its entry says `on_empty: skip`.
5. **Run validators.** All validators run, so the report lists every deterministic finding at once.
6. **Run judges** only if no validator under `on_fail: block` failed or errored. Otherwise judges are reported as `skipped`. The rule is per gate: it covers every package's judges at this gate, and it does not look at validators attached to other gates.
7. **Verdict.** The gate fails if any check under `on_fail: block` failed or errored. A check that fails or errors under `on_fail: warn` is reported, with status `warn` or `error`, and does not fail the gate.

A gate that no installed package attaches a check to passes, and the report says that it ran no checks. A step that must not pass that way names its packages under `requires`.

The result is deterministic given the same lockfile, contracts and validator outputs. Judge verdicts are not deterministic; the report labels them as such and records the score.

### Artifact matching

- A pattern is relative to the workspace root and uses forward slashes. `*` and `?` match within one path segment, `**` matches across segments, and `[...]` and `{a,b}` work as in a shell.
- A pattern cannot be absolute and cannot contain a `..` segment. The schema rejects both, so a check reads files of the workspace only.
- Only regular files match. Symbolic links are not followed.
- `apm_modules/` and `.git/` are never matched. A directory whose name starts with a dot is entered only when the pattern names it literally, as in `.github/workflows/*.yml`. So `**/*.md` does not reach the copies of a package that APM deploys under `apm_modules/` or `.claude/`.
- A check's artifact set is the union of the matches of all its patterns, without duplicates, sorted by path.
- The set holds every matching file in the workspace, not only the files the step changed.

### Fail-closed rules

- A validator that exits non-zero, times out or prints invalid JSON is a failed check with status `error`.
- A judge whose reply is missing or does not match the verdict schema is a failed check with status `error`.
- A check whose artifact set is empty fails with the finding "no artifacts matched" and does not run. An entry of `extends` can declare `on_empty: skip` for a gate where the files may rightly be absent; the check is then reported as `skipped` and does not fail the gate.

## Validator protocol

The engine runs `run.exec` with the package directory as working directory, so relative paths in the command resolve inside the package.

Input, JSON on stdin:

```json
{
  "check": "use-case-template",
  "package": "spec-as-code",
  "loop": "inner",
  "step": "verify",
  "workspace": "/abs/path/to/project",
  "artifacts": ["specs/use-cases/UC-001-place-order.md", "specs/use-cases/UC-002-cancel-order.md"]
}
```

Artifact paths are relative to `workspace`.

Output, JSON on stdout, exit code 0:

```json
{
  "pass": false,
  "findings": [
    {"artifact": "specs/use-cases/UC-002-cancel-order.md", "line": 14, "rule": "missing-section", "message": "Section \"Postconditions\" is missing."}
  ]
}
```

`line` and `rule` are optional. Stderr is captured and shown when the check errors. Any language works; the examples use Go so the project needs no second toolchain.

The `spec-as-code` package carries its own `go.mod` (standard library only). This keeps the validators runnable from `apm_modules/` and keeps them out of the engine's `go build ./...`.

## Judge protocol

```go
type Judge interface {
    Evaluate(ctx context.Context, req JudgeRequest) (JudgeVerdict, error)
}
```

`JudgeRequest` carries the rubric text, the artifacts (path and content) and the optional model. `JudgeVerdict` carries `Score` (0..1) and `Findings` (`artifact`, `criterion`, `message`). The runner passes the check when `Score >= threshold`.

The `claudecli` backend runs:

```
claude -p --tools "" --no-session-persistence --output-format json \
  --system-prompt <judge instructions> --json-schema <verdict schema> [--model <model>]
```

with the rubric and artifacts on stdin. It reads `is_error` and `structured_output` from the JSON result. This shape was confirmed with a live call on the installed CLI. Default timeout is 180 seconds, overridable with `--judge-timeout`.

Tests never call the real CLI; they use a fake `Judge`.

## CLI

| Command | Does |
|---|---|
| `factory validate` | Validates `factory.yaml` and every installed contract against the schemas and semantic rules |
| `factory plan` | Prints, for every step in walk order, the skills and instructions the step would load and the checks that would run, with package, type, `on_fail` and the validator command |
| `factory step --loop <id> --step <id>` | Prints the step brief: the instructions and skills the step loads, in order, with their content |
| `factory gate --loop <id> --step <id>` | Runs one gate |
| `factory run` | Runs every gate in walk order and stops at the first failed gate |

Shared flags: `--workspace` (default: current directory), `--json` (machine-readable report), `--judge-timeout`.

Exit codes: `0` gate passed (warnings allowed), `1` gate failed, `2` configuration or validation error. `validate` and `plan` run no gate and exit `0` or `2`. `factory step` exits `0` when the brief was resolved, also when it is empty.

Check statuses in a report: `pass`, `fail`, `warn` (failed under `on_fail: warn`), `skipped`, `error`.

## The spec-as-code package

**Skill.** `SKILL.md` tells an agent how to write specs as files: one use case per file in `specs/use-cases/`, one business rule per file in `specs/business-rules/`, one actor per file in `specs/actors/`, each from the matching template. The contract declares this skill as a component and gives it to `outer/specify`, the step that writes the specs.

**Extends.** The package extends three steps. At `outer/specify` it gives the skill and runs the two validators. At `inner/verify` it runs the two validators again on every iteration. At `outer/review` it runs the two judges.

**Use case template.**

```markdown
---
id: UC-001
title: Place an order
primary_actor: customer
---
# UC-001 Place an order

## Goal
## Actors
## Preconditions
## Main flow
1. …
## Alternative flows
## Postconditions
## Business rules
- BR-001
```

**Checks.**

| Check | Type | Passes when |
|---|---|---|
| `use-case-template` | validator | Front matter is flat and has `id` (`UC-` + 3 digits, matching the file name prefix), `title` and `primary_actor`; there is one H1 and it starts with the id; sections Goal, Actors, Preconditions, Main flow, Postconditions and Business rules exist in that order; Alternative flows is optional and, when present, sits between Main flow and Postconditions; Main flow has at least one numbered step outside a code fence |
| `rule-references` | validator | Every file in a `business-rules/` directory has an id of `BR-` + 3 digits, and no two share an id; every rule a use case cites is written as `BR-` + 3 digits and is defined by such a file. A file elsewhere does not define a rule, whatever its id |
| `business-wording` | judge | The rubric scores at or above 0.8 over four weighted criteria: no implementation terms (0.4), steps written as actor intent and business response (0.3), statements that can be agreed or disagreed with (0.2), one vocabulary (0.1). One implementation term is enough to fail |
| `actor-consistency` | judge | The rubric scores at or above 0.8 over four weighted criteria: every actor in a use case is defined in `specs/actors/` (0.4), one name per actor (0.3), actors are roles (0.2), the primary actor drives the use case (0.1). One undefined actor is enough to fail |

## Testing

- Unit tests per engine package with `testdata/` fixtures: valid and invalid `factory.yaml` and `contract.yaml`, lockfile parsing, walk order, resolution of `extends`, ordering, deduplication, fail-closed cases.
- Step brief tests: an entry with skills and instructions only, with checks only and with both; two packages extending one step, in lockfile order; a component listed twice; a skill without a file; skills and instructions on a step that runs a loop; a step that loads nothing.
- Gate tests use a fake `Judge` and small fixture validators.
- Validator tests live in the package's nested module and run against good and bad spec fixtures.
- One end-to-end test builds a temporary workspace with a lockfile and an `apm_modules/` tree and runs `factory gate` through the CLI.
- A manual smoke run uses the real tools: `apm install`, `factory validate`, `factory plan`, `factory step --loop outer --step specify`, `factory gate --loop inner --step verify`, then `factory gate --loop outer --step review` for the live judges.

## Open questions on skills and instructions

Skills and instructions as components are part of `v1alpha1`. Three questions were left open when they were added. Each has a working answer in this version and may change.

| Question | This version | Still open |
|---|---|---|
| Precedence when several packages extend one step | None is needed: extension is additive, and lockfile order only fixes the sequence | Whether a factory needs to cap or reorder what a step loads |
| Isolated or shared context | Shared: skills and instructions are loaded into the step's own context | Whether a package can ask for its skill to run in an isolated context |
| Restricting which packages may extend which step | The installed set is the allow-list; `factory plan` shows every contribution per step | A per-step allow-list in `factory.yaml` |

A fourth question came up with exact addressing: whether an entry on a step that runs a loop should apply to that loop's steps. This version says no.

Two more questions came out of the code review of 2026-12-16 and are not answered in this version:

- **Portable addresses.** An entry of `extends` names a loop and a step by the ids one factory chose. A factory with other ids gets none of the package's components. Standard step names, or a map in `factory.yaml` from a package's addresses to the factory's own, would close that. Today the gap is visible, through warnings and `requires`, but not closed.
- **Operator overrides.** `on_fail`, `on_empty` and a judge's threshold are set by the package. The team that operates a factory cannot change them for that factory without forking the package.

## Out of scope

- Running the step's work (launching agents) and iterating a loop until its gates pass. The engine hands over the step brief and stops there.
- Packages that add, remove or reorder steps or loops.
- Components other than skills, instructions, validators and judges (agents, prompts, MCP servers). `type` is an enum so other kinds can be added.
- Checks that run before a step, parallel check execution, caching judge verdicts.
- Built-in declarative validators. `run` is an object so other kinds can be added beside `exec`.
- A second judge backend.

## Known risks

- **Package code runs on your machine.** A validator is an arbitrary command from an installed package. `factory plan` shows every command before anything runs. Install only packages you trust.
- **Skills and instructions steer the agent.** A skill or an instruction loaded into a step is text the agent follows. A package can change how a step is done in any factory that installs it. `factory plan` and `factory step` show what a step loads.
- **APM also deploys skills harness-wide.** `apm install` copies a package's skills into the agent harness (here `.claude/skills/`) regardless of the contract. A skill is therefore guaranteed at its step, but not hidden from the other steps: its description can still be listed there. Scoping it fully needs the harness to launch each step with only its brief.
- **The contract is not hash-pinned.** `apm.lock.yaml` hashes deployed files, and a root `contract.yaml` is not one of them. A changed contract in `apm_modules/` would not be detected.
- **Judges vary between runs.** A judge at a blocking gate can flip on identical input. Thresholds and rubrics need calibration.
- **A judge is only as strict as its rubric's arithmetic.** A judge returns one weighted score over all artifacts. A rubric must be weighted so that breaking a hard requirement cannot reach the threshold. The two `spec-as-code` rubrics let one undefined actor or one implementation term score exactly 0.8 until the review of 2026-12-16; they were re-tiered, and no live judge run has confirmed the new scores yet.
- **Checks read the whole workspace.** Artifact patterns select every matching file, not the files a step changed. A violation in an untouched file blocks an unrelated change, and a judge's cost and prompt size grow with the repository.
- **APM layout assumptions** were verified on 0.27.0 with local packages only. Version 0.42.0 is available and was not tested.
- **Edits to a package need `apm install`** before the engine sees them, because the engine reads `apm_modules/`.
