# Federated Gate Contracts (FGC)

**A contract between a software factory and the packages that extend it. The factory publishes its steps. Each package declares which steps it extends and with what.**

A software factory moves AI agents through loops of steps, with one gate after each step. With FGC, an installed package can add to the two ends of a step:

- **Before the work:** skills and instructions that the agent gets for the step.
- **After the work:** validators, judges and approvals that check the result at the gate.

The format has two files:

| File | Owner | Content |
|---|---|---|
| `factory.yaml` | The team that operates the factory | The loops and steps |
| `contract.yaml` | The team that owns a package | The components of the package and the steps that they extend |

FGC applies two known principles:

- **Federated computational governance:** one team defines the frame. Each other team owns its rules. The engine enforces the rules automatically.
- **Plug-in architecture:** the factory publishes its steps as extension points. Each package declares what it adds to them.

> **Status:** early draft, version `fgc/v1alpha1`. The format can change. See [Status](#status).

This repository contains the pattern, the format reference and the schemas. It contains no engine and no packages. For a simple example factory that is built on FGC, see [Baukasten Factory](https://github.com/teoeter/baukasten-factory).

![A package extends a step of a software factory and attaches its checks to the gates](docs/diagrams/factory-apm-contract.svg)

## Why

In an enterprise, one team operates the factory. Many other teams own knowledge that the factory must apply: security rules, architecture standards, specification templates. These teams can publish their knowledge as packages of skills. But an installed skill does nothing until something uses it. Today there are three options, and each has a problem:

| Option | Problem |
|---|---|
| The agent calls the skill. | The skill runs only if the model sees that it applies. |
| The knowledge stays in the context. | Each step loads the knowledge, and the agent can still ignore it. |
| The factory team writes code that loads the skill at the step. | Each new package needs a change to the factory. |

FGC lets the package itself declare where it applies, in a format that is not tied to one harness:

- **Ship one time.** A package works in each factory that installs it and has the steps that the package names.
- **No change to the factory.** No one writes code for a new package, and no agent must remember to call a skill.
- **Clear ownership.** The team that operates the factory controls its shape. The other teams control its content.
- **One version.** The skill that makes an artifact and the checks for that artifact are in the same package.
- **No new package manager.** A package is an [APM](https://github.com/microsoft/apm) package, or a package from a different agentic package manager. APM supplies the lockfile, the organization policy and the versions.

## How it works

1. You define the loops and steps of your factory in a `factory.yaml`, or you install a package that contains one.
2. You install the packages of the other teams with APM. A package can contain a `contract.yaml`.
3. When a step starts, the engine collects the skills and instructions that the contracts attach to that step. The agent gets them in a step brief.
4. The agent does the work of the step.
5. At the gate, the engine runs the validators, then the judges. Then it asks for the approvals.
6. The gate passes or fails. The report shows each finding with its package and its check.

## Example

### The factory

This `factory.yaml` is the definition of [Baukasten Factory](https://github.com/teoeter/baukasten-factory):

```yaml
apiVersion: fgc/v1alpha1
kind: Factory
name: go-factory
entry: outer

loops:
  outer:
    steps:
      - id: specify
        requires: [spec-as-code]
      - id: plan
        requires: [go-tdd]
      - id: build
        loop: inner
        requires: [go-tdd]
      - id: review
        requires: [code-review]
      - id: release
      - id: observe

  inner:
    steps:
      - id: implement
      - id: verify
        requires: [go-tdd]
      - id: refine
```

- **The names are the addresses.** A contract names a step by its loop and its id, for example `outer/specify`.
- **A step can run a loop.** The step `build` runs the loop `inner` before its own gate.
- **A step can require packages.** If a package under `requires` is not installed, the engine reports a configuration error.

### A contract

`components` says what the package contributes. `extends` says which steps the package extends, and `with` which components.

```yaml
apiVersion: fgc/v1alpha1
kind: Contract
package: spec-as-code

components:
  spec-as-code:
    type: skill

  use-case-template:
    type: validator
    artifacts: ["specs/use-cases/*.md"]
    run:
      exec: [go, run, ./checks/use-case-template]

  business-wording:
    type: judge
    artifacts: ["specs/**/*.md"]
    judge:
      rubric: checks/business-wording/rubric.md
      threshold: 0.8

extends:
  - loop: outer
    step: specify
    with: [spec-as-code, use-case-template]
    on_fail: block

  - loop: inner
    step: verify
    with: [use-case-template]
    on_fail: block

  - loop: outer
    step: review
    with: [business-wording]
    on_fail: block
```

This package extends three steps:

- At `outer/specify`, the agent gets the `spec-as-code` skill before it writes the specifications. Then a validator checks the result at the gate.
- At `inner/verify`, the same validator runs again each time the inner loop verifies its work.
- At `outer/review`, a judge gives a score to the wording.

A contract can also name what the package needs:

- `requires`: the packages that this package depends on. If one is not installed, no step starts.
- `tools`: the tools that the agent needs to follow a skill or an instruction. The team that operates the factory decides in the harness which tools an agent gets.

## Rules

- **Components add up.** If two packages extend one step, the agent gets the two sets. A package cannot remove or replace the components of a different package.
- **A package cannot change the shape of the factory.** It cannot add, remove or reorder steps.
- **A component applies to its step only.** The same is true for the tools that it needs.
- **The order is deterministic.** The same installed packages always give the same skills, instructions and checks in the same sequence.
- **Validators run before judges. An approval comes last.** If a blocking validator fails, the engine does not run the judges of that gate.
- **A gate fails closed.** A check fails if it stops with an error, takes too long, or gives a result that the engine cannot read. A check that finds no artifacts also fails, unless its `extends` entry says `on_empty: skip`.
- **A check blocks or warns.** A failed check with `on_fail: block` fails the gate. A failed check with `on_fail: warn` only shows in the report.
- **An unknown address is not an error.** If an `extends` entry names a step that your factory does not have, the engine skips the entry and shows a warning. Thus one package can work in different factories.

The [format reference](docs/federated-gate-contracts.md) contains the full rules.

> **Security:** a validator is a command from an installed package, and it runs on your machine. A skill or an instruction changes what the agent does in a step. Install only packages that you trust.

## What FGC is not

- **Not a replacement for skills.** A package still ships skills. FGC adds where in the loop the package applies.
- **Not a runtime guardrail.** FGC checks the artifacts of a step. It does not check each tool call of an agent.
- **Not a skill evaluator.** FGC does not test the quality of a skill.
- **Not a workflow engine.** FGC does not start the agent, and it does not control how loops repeat.

## Status

| Part | State |
|---|---|
| Pattern and format | Draft, `fgc/v1alpha1` |
| Schemas | Available |
| Reference engine and example factory | In development, in [Baukasten Factory](https://github.com/teoeter/baukasten-factory) |

These questions are open:

- Can the team that operates the factory limit which packages extend which step?
- Does a component that a package attaches to a step also apply to the loop inside that step?
- How can a package work in a factory that uses different names for its steps?

## Learn more

- [Pattern and format reference](docs/federated-gate-contracts.md)
- [Contract schema](schemas/contract.schema.yaml) and [factory schema](schemas/factory.schema.yaml)
- [Baukasten Factory](https://github.com/teoeter/baukasten-factory): a modular software factory that is built on FGC
- [Run the factory with its packages](https://github.com/teoeter/baukasten-factory/blob/main/docs/run-the-factory.md)
