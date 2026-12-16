# Run the factory with a package

This guide shows how to run the software factory of this repository with the `spec-as-code` package. You install the package, look at what it adds to each step, and run the gates.

The same commands work for each package that ships a [Federated Gate Contract](federated-gate-contracts.md).

Steps 1 to 7 run the gates on work that you or your own harness did. To let the factory do the work with agents, go to [Let the factory do the work](#let-the-factory-do-the-work).

## What you need

| Tool | Used for | Tested version |
|---|---|---|
| Go | Builds the engine and runs the validators of the package | 1.25 |
| [APM](https://github.com/microsoft/apm) | Installs the package | 0.27.0 |
| Claude Code CLI (`claude`), logged in | Runs the judges, and the agents of `factory produce`. Not necessary for validators | 2.1 |

Run all commands from the root of the repository.

## 1. Install the package

`apm.yml` names the packages of this factory. It contains one package, `./packages/spec-as-code`.

```sh
apm install
```

APM does three things:

- It copies the package to `apm_modules/`. The engine reads the contract and the checks from there.
- It writes `apm.lock.yaml`. The order of the packages in this file is the order in which the engine applies them.
- It copies the skills of the package to `.claude/skills/`.

## 2. Build the engine

```sh
go build -o bin/factory ./cmd/factory
```

## 3. Validate the factory and the contracts

```sh
bin/factory validate
```

```
factory.yaml and 1 contract(s) are valid
```

The engine rejects a contract that has a wrong structure, that names a component it does not define, or that declares a skill the package does not contain. An `extends` entry that points to a step your factory does not have gives a warning, not an error.

## 4. See what the package adds to each step

```sh
bin/factory plan
```

```
outer/specify
  loads skill spec-as-code/spec-as-code
  1. spec-as-code/use-case-template  validator  block  go run ./checks/use-case-template
  2. spec-as-code/rule-references  validator  block  go run ./checks/rule-references
outer/plan
  no checks attached
inner/implement
  no checks attached
inner/verify
  1. spec-as-code/use-case-template  validator  block  go run ./checks/use-case-template
  2. spec-as-code/rule-references  validator  block  go run ./checks/rule-references
inner/refine
  no checks attached
outer/build
  no checks attached
outer/review
  1. spec-as-code/business-wording  judge  block  rubric checks/business-wording/rubric.md
  2. spec-as-code/actor-consistency  judge  block  rubric checks/actor-consistency/rubric.md
outer/release
  no checks attached
outer/observe
  no checks attached
```

The plan runs nothing. It shows each command that a gate will run on your machine. Read it before you run a gate with a package that you do not know.

## 5. Get the brief of a step

The brief is what the agent loads before it does the work of a step: the instructions and the skills that the packages give to this step.

```sh
bin/factory step --loop outer --step specify
```

```
step outer/specify: 0 instruction(s), 1 skill(s)

=== skill spec-as-code/spec-as-code (apm_modules/_local/spec-as-code/.apm/skills/spec-as-code)
---
name: spec-as-code
...
```

Add `--json` to get the brief as data. Each entry has the package, the name, the path and the content.

The `step` command does not start the agent. The harness that starts the agent gives it the content of the brief. The agent then writes the artifacts of the step. For `outer/specify`, the artifacts are the files in `specs/`. The command `factory produce` is such a harness: see [Let the factory do the work](#let-the-factory-do-the-work).

## 6. Run the gate of a step

```sh
bin/factory gate --loop inner --step verify
```

```
gate inner/verify: PASS
  pass    spec-as-code/use-case-template (validator, block)
  pass    spec-as-code/rule-references (validator, block)
```

If a use case does not have the "Postconditions" section and cites a business rule that does not exist, the same gate fails:

```
gate inner/verify: FAIL
  fail    spec-as-code/use-case-template (validator, block)
          specs/use-cases/UC-001-place-order.md [missing-section] Section "Postconditions" is missing.
  fail    spec-as-code/rule-references (validator, block)
          specs/use-cases/UC-001-place-order.md:34 [unknown-rule] BR-009 is cited here but no business rule file defines it.
```

Each finding shows the package, the check, the file and the rule. Give the findings to the agent, let it correct the files, and run the gate again.

## 7. Run all gates

```sh
bin/factory run
```

The engine runs each gate in the order of the plan and stops after the first gate that fails. The gate `outer/review` has two judges. Each judge is one call of `claude -p`, so this command uses your Claude account.

A judge gives a score from 0 to 1. The check passes when the score is not less than the threshold in the contract. The score of a judge can change between two runs on the same files.

## Let the factory do the work

`factory produce` sends one change request through the factory. For each step, it starts an agent with `claude -p`, gives the agent the brief of the step, and runs the gate of the step. If the gate fails, the agent gets the findings and does the work again.

The example workspace `examples/shop/` has three packages:

| Package | Adds |
|---|---|
| `spec-as-code` | The skill to write specs at `outer/specify`, and the checks of the specs |
| `go-tdd` | Instructions to plan, implement and verify Go code in `app/`, and the checks of the plan and the code |
| `sign-off` | An approval check at `outer/release`: a person must approve before the change is released |

### Start a run

```sh
go build -o bin/factory ./cmd/factory
cd examples/shop
apm install
../../bin/factory plan
../../bin/factory produce "The shop gives loyalty points. A customer earns one loyalty point for every full euro of an order, at the moment the order is paid."
```

A run uses your Claude account. `runner.yaml` sets an upper limit for the cost of one run.

This is the output of a run with a longer form of this request. The findings of the judge are left out here:

```
run 20261216-203345-64a8
step outer/specify: agent started, attempt 1 of 3
step outer/specify: agent finished: 7 turn(s), $0.23, 25s
gate outer/specify: PASS
  pass    spec-as-code/use-case-template (validator, block)
  pass    spec-as-code/rule-references (validator, block)
step outer/plan: agent started, attempt 1 of 3
step outer/plan: agent finished: 4 turn(s), $0.10, 28s
gate outer/plan: PASS
  pass    go-tdd/plan-coverage (validator, block)
step inner/implement: agent started, attempt 1 of 3
step inner/implement: agent finished: 12 turn(s), $0.17, 47s
gate inner/implement: PASS
  no checks attached
step inner/verify: agent started, attempt 1 of 3
step inner/verify: agent finished: 4 turn(s), $0.06, 9s
gate inner/verify: PASS
  pass    go-tdd/go-test (validator, block)
  pass    go-tdd/use-case-tests (validator, block)
  pass    spec-as-code/use-case-template (validator, block)
  pass    spec-as-code/rule-references (validator, block)
step inner/refine: no guidance installed, no agent started
gate inner/refine: PASS
  no checks attached
gate outer/build: PASS
  pass    go-tdd/go-test (validator, block)
  pass    go-tdd/use-case-tests (validator, block)
step outer/review: no guidance installed, no agent started
gate outer/review: PASS
  pass    spec-as-code/business-wording (judge, block) score 0.90
  pass    spec-as-code/actor-consistency (judge, block) score 1.00
step outer/release: no guidance installed, no agent started
gate outer/release: PENDING
  pending sign-off/release-sign-off (approval, block)
          waiting for a person to approve 16 file(s)

run 20261216-203345-64a8: awaiting-approval
  request: The shop gives loyalty points. ...
  cost:    $0.57 in 4 agent session(s)
  note:    gate outer/release waits for approval: run `factory approve`, then `factory produce --resume 20261216-203345-64a8`
```

The run wrote three use cases, four business rules and one actor to `specs/`, one plan to `plans/`, and a Go module with tests to `app/`. It stops at `outer/release` with exit code 3, because the `sign-off` package asks for a person there.

The cost and the time are from one run with the model `sonnet`. A different request, a different model or a gate that fails gives different numbers.

### What the runner does at each step

1. **It resolves the brief.** If no package gives a skill or an instruction to the step, the runner starts no agent. The factory has no features of its own.
2. **It starts the agent.** Each attempt is a new session. The agent sees the brief of this step, the checks of the gate, the change request, the reports of the earlier steps, and the findings of the last failed gate. It does not see `CLAUDE.md` or the skills and rules that APM copied to `.claude/`.
3. **It compares the protected paths.** An agent must not change what judges its work. If one of these paths is different after the session, the run fails and does not try again: `apm_modules/`, `apm.lock.yaml`, `apm.yml`, `factory.yaml`, `runner.yaml`, `.factory/`, `.claude/`.
4. **It runs the gate.** A gate that passes lets the run go to the next step.
5. **A gate that fails sends its findings back to the work.** The work is done again, up to `max_attempts`. For a step that runs a loop, the work is the loop: if `outer/build` fails, the inner loop runs again and its agents get the findings of `outer/build`.

If a gate fails at a step that has no agent, nothing can repair the result, and the run fails immediately. Thus attach a check to the gate of a step whose agent can repair what the check finds.

This is a gate that sends a loop back to work. A person changed the code by hand so that the tests fail. The agent of `inner/implement` gets the findings of `outer/build` and repairs the code:

```
gate outer/build: FAIL
  fail    go-tdd/go-test (validator, block)
          app [go-test] `go test ./...` failed in app/: exit status 1
--- FAIL: TestPointsFor (0.00s)
    points_test.go:9: PointsFor(99)=9 want 0
...
loop inner: pass 2 of 3, sent back by gate outer/build
step inner/implement: agent started, attempt 1 of 3
step inner/implement: agent finished: 8 turn(s), $0.06, 14s
...
gate outer/build: PASS
  pass    go-tdd/go-test (validator, block)
  pass    go-tdd/use-case-tests (validator, block)
```

### Approve or reject

An approval check holds its gate until a person decides. The gate is then `pending`: it did not pass and it did not fail.

```sh
../../bin/factory status
../../bin/factory approve --by ana
../../bin/factory produce --resume latest
```

```
approved sign-off/release-sign-off at gate outer/release for ana: 16 file(s)
continue with: factory produce --resume 20261216-203345-64a8
```

```
run 20261216-203345-64a8
gate outer/release: PASS
  pass    sign-off/release-sign-off (approval, block)
step outer/observe: no guidance installed, no agent started
gate outer/observe: PASS
  no checks attached

run 20261216-203345-64a8: completed
  request: The shop gives loyalty points. ...
  cost:    $0.57 in 4 agent session(s)

  passed            outer/specify  (1 agent session(s))
  passed            outer/plan  (1 agent session(s))
  passed            inner/implement  (1 agent session(s))
  passed            inner/verify  (1 agent session(s))
  passed            inner/refine
  passed            outer/build
  passed            outer/review
  passed            outer/release
  passed            outer/observe
```

- `factory approve` without `--loop` and `--step` decides the gate that the latest run waits at. `--by` names the person. The default is your user name.
- An approval is for the files as they are now. If a file changes after the approval, the gate asks again.
- `factory approve --reject --reason "..."` records a rejection. The reason is a finding: it goes back to the agent of the step, if the step has one.
- The runner asks for an approval only after all blocking validators and judges of the gate passed.
- An agent cannot approve. Approvals are in `.factory/approvals/`, which is a protected path.

To run the factory without a person, remove `sign-off` from `apm.yml` and run `apm install`.

### Stop, continue and look at a run

| Command | Does |
|---|---|
| `factory produce "<request>"` | Starts a run. `--request-file <file>` reads the request from a file |
| `factory produce "<request>" --until outer/plan` | Stops after the gate of `outer/plan` passed |
| `factory produce "<request>" --from outer/plan` | Starts at `outer/plan`. The steps before it do not run |
| `factory produce --resume <run-id>` | Continues a run that is not completed. `latest` is the newest run |
| `factory status [run-id]` | Shows each step of a run, the number of agent sessions, and the cost |

A run that continues does not do the steps again that passed. The first step that did not pass starts with its gate, because you can repair a file or give an approval between two runs. If the gate fails, the agent starts with a new count of attempts.

Each run has a record in `.factory/runs/<run-id>/`:

| File | Content |
|---|---|
| `run.json` | The state of the run: each step, each attempt, session ids, cost, and each tool call that was refused |
| `<nnn>-<loop>-<step>/system.md` | The rules, the gate and the brief that the agent got |
| `<nnn>-<loop>-<step>/task.md` | The task of this attempt, with the findings of the last failed gate |
| `<nnn>-<loop>-<step>/report.md` | The last message of the agent |
| `<nnn>-<loop>-<step>/gate.json` | The result of the gate |

To see all that an agent did, use the session id from `run.json`: `claude --resume <session-id>`.

### Settings: runner.yaml

`runner.yaml` belongs to the team that operates the factory. It is not part of the FGC format. Without the file, an agent can read and edit files, has no shell, and gets 3 attempts of 30 minutes each.

```yaml
apiVersion: factory-runner/v1alpha1
kind: Runner

# Upper limit for all agent sessions of one run, in US dollars.
budget_usd: 10

defaults:
  model: sonnet
  tools: [Read, Glob, Grep, Edit, Write]
  max_attempts: 3
  budget_usd: 2
  timeout_minutes: 20

steps:
  inner/implement:
    tools: [Read, Glob, Grep, Edit, Write, "Bash(go *)", "Bash(gofmt *)"]
    budget_usd: 3
```

| Field | Meaning |
|---|---|
| `budget_usd` at the top | Upper limit for one run. The run fails before it starts a session when the limit is reached |
| `defaults` | Settings for each step that does not set its own |
| `steps.<loop>/<step>` | Settings for one step. A field that is set replaces the default. A step that the factory does not have is an error |
| `tools` | All that the agent can use, as permission rules of Claude Code. The agent cannot ask a person, so each other tool call is refused |
| `max_attempts` | How many times the work of the step is done. For a step that runs a loop: how many times the loop runs |
| `budget_usd` in a step | Upper limit for one agent session |
| `timeout_minutes` | Time limit for one agent session |

> **Security:** an agent with a shell tool runs commands on your machine, and `go test` runs code that an agent wrote. The protected paths keep the gate safe, not the machine. Use a container or a virtual machine for requests that you do not trust.

## Exit codes and flags

| Exit code | Meaning |
|---|---|
| `0` | The gate passed. Warnings are possible |
| `1` | A gate failed, or a run failed |
| `2` | The configuration is wrong, for example a contract that is not valid |
| `3` | A gate waits for the approval of a person |

| Flag | Meaning | Default |
|---|---|---|
| `--workspace` | The root of the project, with `factory.yaml` and `apm.lock.yaml` | Current directory |
| `--factory` | The factory definition, relative to the workspace | `factory.yaml` |
| `--json` | Machine-readable output | Off |
| `--judge-timeout` | Time limit for one judge call | `3m` |
| `--runner` | The settings of `factory produce`, relative to the workspace. The file is optional | `runner.yaml` |

In a CI pipeline, run `bin/factory gate` or `bin/factory run` and use the exit code. Use `--json` to keep the report.

## After you change a package

The engine reads packages from `apm_modules/` only. If you change files in `packages/spec-as-code/`, install again:

```sh
apm install
bin/factory validate
```

## Add a different package

1. Add the package to `dependencies` in `apm.yml`.
2. Run `apm install`.
3. Run `bin/factory validate`, then `bin/factory plan`.

The plan shows the new package at each step that it extends. You do not change `factory.yaml` or the engine.

## Related documents

- [Pattern and format reference](federated-gate-contracts.md)
- [Contract schema](../schemas/contract.schema.yaml)
- [Factory schema](../schemas/factory.schema.yaml)
- [Runner settings schema](../schemas/runner.schema.yaml)
- [Design of the runner](superpowers/specs/2026-12-16-factory-runner-design.md)
