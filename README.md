# Federated Gate Contracts (FGC)

**A portable contract between a software factory and the packages that extend it. The package author declares the integration points. The factory author does not need to know the internal structure of a package.**

A software factory moves AI agents through loops of steps, with one gate after each step. Skills and hooks give a package its capabilities. They do not say when those capabilities must take part in the lifecycle of a factory. FGC adds that part as one file in the package, the contract.

The format has two files:

| File | Owner | Content |
|---|---|---|
| `contract.yaml` | The team that owns a package | The components of the package and the steps that they extend |
| `factory.yaml` | The team that operates the factory | The loops and steps. Their names are the addresses that a contract uses |

With a contract, a package can add to the two ends of a step:

- **Before the work:** skills and instructions that the agent gets for the step.
- **After the work:** validators, judges and approvals that check the result at the gate.

> **Status:** early draft, version `fgc/v1alpha1`. The format can change. See [Status](#status).

![A package extends a step of a software factory and attaches its checks to the gates](docs/diagrams/factory-apm-contract.svg)

## This repository

This repository contains the contract and the format. It contains no engine and no packages.

| Path | Content |
|---|---|
| [docs/federated-gate-contracts.md](docs/federated-gate-contracts.md) | The pattern and the format reference: each field, the interfaces of the checks, and what an engine must do |
| [schemas/contract.schema.yaml](schemas/contract.schema.yaml) | The schema of `contract.yaml` |
| [schemas/factory.schema.yaml](schemas/factory.schema.yaml) | The schema of `factory.yaml` |

The factory is in a different repository. [Baukasten Factory](https://github.com/teoeter/baukasten-factory) is a modular factory that is built on FGC. It contains the reference engine and the example packages.

## Why

In an enterprise, one team operates the factory. Many other teams own knowledge that the factory must apply: security rules, architecture standards, the pipeline, specification templates. These teams can publish their knowledge as packages of skills. But an installed skill does nothing until something uses it. Today there are three options, and each has a problem:

| Option | Problem |
|---|---|
| The agent calls the skill. | The skill runs only if the model sees that it applies. |
| The knowledge stays in the context. | Each step loads the knowledge, and the agent can still ignore it. |
| The factory team writes code that loads the skill at the step. | Each new package needs a change to the factory, and the factory team must know how each package works. |

None of these options scales to many teams. FGC lets the package itself declare where it applies, in a format that is not tied to one harness:

- **Ship one time.** A package works in each factory that installs it and has the steps that the package names.
- **No change to the factory.** No one writes code for a new package, and no agent must remember to call a skill.
- **Clear ownership.** The team that operates the factory controls its shape. The other teams control its content.
- **One version.** The skill that makes an artifact and the checks for that artifact are in the same package.
- **No new package manager.** A package is an [APM](https://github.com/microsoft/apm) package, or a package from a different agentic package manager. APM supplies the lockfile, the organization policy and the versions.

FGC applies two known principles:

- **Federated computational governance:** one team defines the frame. Each other team owns its rules. The engine enforces the rules automatically.
- **Plug-in architecture:** the factory publishes its steps as extension points. Each package declares what it adds to them.

## The contract

A `contract.yaml` is at the root of a package. It has two parts:

- `components` says what the package contributes.
- `extends` says which steps the package extends, and `with` which components. These entries are the integration points of the package.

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

### Components

A package defines a component one time. Any number of `extends` entries can then name it. The type of a component decides where it applies:

| Type | Where | What it is |
|---|---|---|
| `skill` | Before the work | A skill of the package. The agent gets it for the step. |
| `instruction` | Before the work | An instruction of the package. The agent gets it for the step. |
| `validator` | At the gate | A command of the package. It reads a request on stdin and writes a verdict to stdout. You can write it in any language. |
| `judge` | At the gate | A rubric and a threshold. A model gives a score to the artifacts. |
| `approval` | At the gate | The sign-off of a person on the artifacts. |

### Integration points

Each `extends` entry names one step and the components that the step gets:

| Field | Meaning |
|---|---|
| `loop`, `step` | The address of the step |
| `with` | The components that the step gets |
| `on_fail` | `block` (default): a failed check fails the gate. `warn`: a failed check only shows in the report |
| `on_empty` | `fail` (default): a check that finds no artifacts fails. `skip`: the engine skips the check |

A contract can also name what the package needs:

- `requires`: the packages that this package depends on. If one is not installed, no step starts.
- `tools`: the tools that the agent needs to follow a skill or an instruction. The team that operates the factory decides in the harness which tools an agent gets.

## The factory definition

A `factory.yaml` is the other side of the contract. It publishes the loops and steps that packages can extend. This one is the definition of [Baukasten Factory](https://github.com/teoeter/baukasten-factory):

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
- **A step has no skills and no checks of its own.** All of them come from the installed packages.
- **A step can run a loop.** The step `build` runs the loop `inner` before its own gate.
- **A step can require packages.** If a package under `requires` is not installed, the engine reports a configuration error.
- **The definition can be a package too.** A `factory.yaml` is a file of the project or the content of an installed package. A complete factory is then a list of installed packages.

## How an engine applies the contracts

1. The engine reads the `factory.yaml` and the `contract.yaml` of each installed package.
2. When a step starts, the engine collects the skills and instructions that the contracts attach to that step. The agent gets them in a step brief.
3. The agent does the work of the step.
4. At the gate, the engine runs the validators, then the judges. Then it asks for the approvals.
5. The gate passes or fails. The report shows each finding with its package and its check.

## Rules

- **Components add up.** If two packages extend one step, the agent gets the two sets. A package cannot remove or replace the components of a different package.
- **A package cannot change the shape of the factory.** It cannot add, remove or reorder steps.
- **A component applies to its step only.** The same is true for the tools that it needs.
- **The order is deterministic.** The same installed packages always give the same skills, instructions and checks in the same sequence.
- **Validators run before judges. An approval comes last.** If a blocking validator fails, the engine does not run the judges of that gate.
- **A gate fails closed.** A check fails if it stops with an error, takes too long, or gives a result that the engine cannot read. A check that finds no artifacts also fails, unless its `extends` entry says `on_empty: skip`.
- **A check blocks or warns.** A failed check with `on_fail: block` fails the gate. A failed check with `on_fail: warn` only shows in the report.
- **An unknown address is not an error.** If an `extends` entry names a step that your factory does not have, the engine skips the entry and shows a warning. Thus one package can work in different factories.

The [format reference](docs/federated-gate-contracts.md) contains the full rules. It calls the engine the *host*, and it lists what a host must do to conform to the format.

> **Security:** a validator is a command from an installed package, and it runs on your machine. A skill or an instruction changes what the agent does in a step. Install only packages that you trust.

## Validate a file

The schemas are JSON Schema (draft 2020-12) in YAML. Each tool that can read such a schema can validate your files, for example [check-jsonschema](https://github.com/python-jsonschema/check-jsonschema):

```sh
check-jsonschema --schemafile schemas/contract.schema.yaml contract.yaml
check-jsonschema --schemafile schemas/factory.schema.yaml factory.yaml
```

A schema checks the structure of one file. Some rules need more than that, for example that each package under `requires` is installed. An engine checks these rules. The header of each schema lists them.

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

The format reference lists [all open questions](docs/federated-gate-contracts.md#open-questions).

## Learn more

- [Pattern and format reference](docs/federated-gate-contracts.md)
- [Contract schema](schemas/contract.schema.yaml) and [factory schema](schemas/factory.schema.yaml)
- [Baukasten Factory](https://github.com/teoeter/baukasten-factory): a modular software factory that is built on FGC
- [Run the factory with its packages](https://github.com/teoeter/baukasten-factory/blob/main/docs/run-the-factory.md)
