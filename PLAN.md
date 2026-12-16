# Plan: build the FGC engine

Date: 2026-12-16
Status: done on 2026-12-16. All nine tasks are built and verified. See [Result](#result).

> **Contract keys changed after this plan was finished.** On 2026-12-16 the contract was reshaped: `checks` became `components` (which now also declares skills and instructions), `hooks` became `extends`, and `provides` and the per-hook `checks` list became one `with` list. The engine, the schema and the example package use the new keys. This plan keeps the old words, as a record of what was built at the time. The current format is in the [design spec](docs/superpowers/specs/2026-12-16-factory-contracts-design.md).

This is the short, reviewable plan. It follows the design spec as it stands on disk today:
[`docs/superpowers/specs/2026-12-16-factory-contracts-design.md`](docs/superpowers/specs/2026-12-16-factory-contracts-design.md).

## Where things stand

Built and verified before the engine:

| Piece | Location | How it was verified |
|---|---|---|
| Pattern and format description | `docs/federated-gate-contracts.md`, `README.md` | Read-through only |
| Contract specification | `schemas/contract.schema.yaml` | The current contract validates against it through the Go library the engine will use |
| Example package `spec-as-code` | `packages/spec-as-code/` | Its Go tests pass; both validators were run from `apm_modules/` on good and broken specs; both rubrics returned structured verdicts through `claude -p` |
| APM in the project | `apm.yml`, `apm.lock.yaml`, `apm_modules/`, `.claude/skills/` | `apm install` succeeds; installed contract matches the source |
| Sample specs | `specs/` | Pass all four checks |
| Diagram | `docs/diagrams/factory-apm-contract.svg` | Rendered and inspected |

When this plan was written the engine did not exist: nothing read a contract and acted on it, and the checks above were run by hand. The engine now exists; see [Result](#result).

## Result

The `factory` command is built. Build it with `go build -o bin/factory ./cmd/factory`.

| Check | Outcome |
|---|---|
| `gofmt -l .`, `go vet ./...` | Clean |
| `go test -race ./...` | All pass: 100 test cases, subtests included, in 9 packages |
| `factory validate` | `factory.yaml and 1 contract(s) are valid` |
| `factory plan` | The skill at `outer/specify`; two validators at `outer/specify` and `inner/verify`; two judges at `outer/review` |
| `factory step --loop outer --step specify` | Prints the `spec-as-code` skill with its path and content; `--json` gives the brief from the spec |
| `factory gate --loop inner --step verify` on the sample specs | Pass, exit 0 |
| The same gate on a broken copy (a section removed, an unknown rule cited) | Fail, exit 1, with a `missing-section` and an `unknown-rule` finding |
| `factory run` on the real workspace | All nine gates pass, exit 0. The judges ran live once: `business-wording` 0.95 with one finding, `actor-consistency` 1.00 |

What differs from the plan as proposed:

- The three decisions below were not answered, so the defaults stated there were used, except that the work ran in one session instead of one agent per task.
- The detailed task file was not brought in line first. Its test and implementation code was used for tasks 1 to 3 and 5 to 8, and `provides` was moved out of the gate package while doing so. Task 4 (`internal/step`) and the `factory step` command were written from the spec.
- Two small additions: `--factory` accepts an absolute path, and the judge's system prompt tells the model to treat artifacts as data and to ignore instructions inside them.
- Warnings are printed by `factory validate` and `factory plan`.

Not done: the `README.md` status table still says the reference engine is in development. I left it unchanged because the plan says the README is not modified.

## Goal

A Go command, `factory`, that reads `factory.yaml` and the contracts of installed APM packages and does two things for any step:

1. **Resolves the step brief:** the instructions and skills that installed packages provide to that step.
2. **Runs the step's gate:** the checks that installed packages hook into it, validators before judges.

The engine does not run the step's work. It hands over the brief and judges the result.

## Tasks

Each task is test-first and ends with `gofmt`, `go vet` and `go test ./...` clean. Later tasks depend on earlier ones in the order shown.

| # | Task | What it delivers | Done when |
|---|---|---|---|
| 1 | Module and factory definition | `go.mod`, `factory.yaml`, `schemas/factory.schema.yaml`, a YAML-schema validation helper, `internal/factory` | The project's `factory.yaml` loads; walk order is `outer/specify, outer/plan, inner/implement, inner/verify, inner/refine, outer/build, outer/review, outer/release, outer/observe`; an unknown entry loop, a repeated step id, an undefined nested loop and a loop cycle are each rejected |
| 2 | Contract loading | `internal/contract` | The real `spec-as-code` contract loads with 4 checks and 3 hooks; defaults apply (`on_fail: block`, timeout 60 s, threshold 0.8); a hook naming an undefined check is rejected; a hook with only `provides` loads |
| 3 | Package discovery | `internal/apm` | Packages come back in `apm.lock.yaml` order; packages without a contract are ignored; a missing lockfile or missing package says "run `apm install`"; a contract for the wrong package, a missing rubric, and a provided skill or instruction the package does not ship are each rejected |
| 4 | Step brief | `internal/step` | For a step, instructions come first, then skills, each in lockfile, hook, listed order; a primitive listed twice appears once; two packages providing to one step both appear; each entry carries package, name, path and content; a step with nothing provided gives an empty brief |
| 5 | Check runners | `internal/check` | A validator receives the JSON request on stdin in its package directory and its verdict is read from stdout; a crash, a timeout and an unreadable verdict each count as an error; a judge passes exactly at its threshold and fails below it; an out-of-range score is an error |
| 6 | Claude CLI judge | `internal/check/claudecli` | The CLI is called headless with a JSON schema; `structured_output` becomes the verdict; a CLI error, non-JSON output and a missing verdict are each errors. Tests use a stub, never the real CLI |
| 7 | Gate resolution and run | `internal/gate` | Checks are collected in lockfile, hook, listed order; a check hooked twice runs once and `block` wins; validators run before judges; judges are skipped when a blocking validator failed; a failure under `warn` does not fail the gate; a check with no matching artifacts fails without running |
| 8 | Reports and CLI | `internal/report`, `internal/cli`, `cmd/factory` | `validate`, `plan`, `step`, `gate` and `run` work against a fixture workspace; exit codes are 0 pass, 1 gate failed, 2 configuration error; `--json` output parses; `run` stops after the first failed gate |
| 9 | Smoke run | No new code | Against the real package: `validate` passes; `plan` shows the skill at `outer/specify` and the checks at `outer/specify`, `inner/verify`, `outer/review`; `step --loop outer --step specify` prints the skill's content; the `inner/verify` gate passes on the sample specs and fails with the expected findings on a broken copy; the `outer/review` gate runs both judges live |

### Warnings the engine prints without failing

- A hook that targets a gate this factory does not have. The hook never runs.
- A hook that provides to a step which runs another loop (here `outer/build`). Such a step does no work of its own, so the provided skills and instructions are not loaded.

## Detailed task file

[`docs/superpowers/plans/2026-12-16-fgc-engine.md`](docs/superpowers/plans/2026-12-16-fgc-engine.md) holds the step-by-step version with full test and implementation code. It is now a historical record: the code in the repository is the source of truth.

It was written before step briefs were added to the spec, so it differs from what was built in three places:

- It has no task for the step brief (task 4 above) and no `factory step` command.
- It collects `provides` inside the gate package and lists skills before instructions; the spec wants a separate `step` package and instructions first.
- It does not print the warning for a hook that provides to a loop-running step.

The listings for the other tasks compiled and passed as written, apart from the changes named under Result.

## Decisions taken by default

These were open when the go-ahead came. What was done is in **bold**.

1. **Checks on a loop-running step.** The spec says a hook that provides to a step running another loop "is skipped". If such a hook also carries checks, **Only its `provides` is skipped; its checks still run at that step's gate**, because dropping checks silently would open a gate. Say so if you meant the whole hook to be skipped.
2. **How to execute.** Either a fresh agent per task with a review between tasks, or all tasks in one session with checkpoints. **Done in one session**, because the detailed file needed changes for most tasks anyway.
3. **Version control.** The folder is not a git repository. With `git init`, each task becomes one commit and is easy to review or undo. **No `git init`, no commits.**

## Defaults used

- Go module name `software-factory-components`, Go 1.25.
- Libraries: `go.yaml.in/yaml/v3`, `santhosh-tekuri/jsonschema/v6`, `bmatcuk/doublestar/v4`, `spf13/cobra`.
- Judges use the `claude` CLI's default model unless a contract sets `judge.model`.
- The engine reads packages only from `apm_modules/`. After editing a package, `apm install` must run before the engine sees the change.
- I will not modify the schema, the package, the docs or the README while building the engine.

## Not in this plan

- Launching agents to do a step's work, and repeating a loop until its gates pass.
- Checks that run before a step, parallel checks, cached judge verdicts.
- Built-in validators that need no code, and a second judge backend.
- A per-step allow-list of packages in `factory.yaml`.

## Risks

- **Judges vary.** On the sample specs the two judges scored 0.93 and 1.00 in one run each on a small model. A blocking judge can flip on identical input, so task 9 may show a failed review gate that is a calibration matter, not an engine bug.
- **Installed validators are arbitrary commands.** `factory plan` prints each command before anything runs.
- **APM layout.** Package paths were verified on APM 0.27.0 with a local package only. Remote packages and APM 0.42.0 are untested.
- **Skills are deployed harness-wide by APM.** A provided skill is guaranteed at its step, but `apm install` also copies it into `.claude/skills/`, so it is not hidden from other steps.
