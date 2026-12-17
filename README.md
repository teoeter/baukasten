# Baukasten

**Build a modular enterprise ready software factory as code. The factory defines the steps. The packages add the components.**

Baukasten is a pattern and a file format to define a software factory as code. Two files describe the factory: a `factory.yaml` defines its loops and steps, and a `contract.yaml` in each package says which steps the package extends. The files are in version control, and a package manager installs them. No one writes code to add a component to the factory.

This lets an enterprise build its software factory from packages. One team defines the loops and steps of the factory. Other teams publish packages. Each installed package extends the steps that it names with its components: skills and instructions that the agent gets for the work, and validators and judges that check the result at the gate after the work.

The factory itself is a package too. Thus a project gets a complete factory when it installs a set of packages: one package for the loops and steps, and one package for each thing that the factory can do.

The pattern and its file format are named **Federated Gate Contracts (FGC)**. With FGC, each installed package tells the factory which steps it extends and how.

FGC applies two known principles:

- **Federated computational governance:** one team defines the frame. Each other team owns its rules. The engine enforces the rules automatically.
- **Plug-in architecture:** the factory publishes its steps as extension points. Each package declares what it adds to them.

> **Status:** early draft, version `fgc/v1alpha1`. The format can change. See [Status](#status).

This repository contains the pattern and the format. For a working factory that is built with them, with an engine and five packages, see [Baukasten Factory](https://github.com/teoeter/baukasten-factory).

![A package extends a step of a software factory and attaches its checks to the gates](docs/diagrams/factory-apm-contract.svg)

## Why

A software factory moves AI agents through loops of steps: specify, plan, build, review, release. In an enterprise, one team operates the factory. Many other teams own knowledge that the factory must apply: security rules, architecture standards, specification templates.

These teams can already package their knowledge as agentic primitives, for example skills, and publish the packages. But an installed skill does nothing until something uses it. To make a package act at a specific point in the loop, you have three options today:

- **The agent calls the skill.** This depends on the model. The skill runs only if the model sees that it applies.
- **The knowledge stays in the context.** Each step then loads the knowledge, including the steps that do not need it. The agent can still ignore it.
- **The factory team writes custom code that loads the skill at the step.** Each new package then needs a change to the factory. The team that owns the package cannot ship or version this code.

Extension points are not new. Many systems let a component register for an event or a stage: plugins, middleware, lifecycle hooks, event subscriptions. But each of these mechanisms belongs to one host. The registration is written for that host, and it is often not part of the package.

What is missing is a portable contract at the level of the package: a way for the package itself to declare the steps of the loop where it applies, in a format that is not tied to one harness. Without this contract, each new component of the factory becomes a change to the factory itself. FGC supplies the contract:

- The factory publishes its loops and steps as addresses.
- A package declares in a contract which steps it extends.
- The engine applies the components of each package at the steps that the package names.

The factory becomes a frame of steps, and the components come from packages. A team ships a package one time. The package then works in each factory that installs it and has the steps that the package names. No one changes the factory, and no agent must remember to call a skill.

## What is new

**FGC adds the combination: packages from a package manager contribute both validators and judges to the SDLC loop steps of a factory that they do not own.**

**FGC builds on enterprise-ready technology.** FGC does not bring its own package manager or registry. A package is an [APM](https://github.com/microsoft/apm) package or a package from any other agentic package manager. APM is the open-source Agent Package Manager from Microsoft. Thus a factory gets these functions from APM:

- A lockfile records the installed version of each package.
- An organization policy controls which packages a team can install.
- Each team publishes and versions its own packages.

## The idea

1. **The factory is predefined and empty.** The factory defines loops, steps, and one gate after each step. The names of the loops and steps are the addresses that packages extend. A step has no built-in skills. A gate has no built-in checks. The definition is one file, `factory.yaml`. The team that operates the factory keeps the file in the project or publishes it as a package.
2. **A package extends a step.** A package names a step by its address, for example `outer/specify`. The package can add to the two ends of that step:
   - **Before the work:** skills and instructions that the agent loads for this step.
   - **After the work:** checks that run at the gate of this step.
3. **A package owns its components.** The team that owns the knowledge owns the package. The skill that makes an artifact and the checks for that artifact are in one package. They have the same version.
4. **Contracts federate.** Each package declares in a contract which steps it extends. A step gets all the components that the installed packages attach to it. There is no central list.

A package can attach to each step of the factory. A package cannot add, remove, or reorder the steps of a factory that a different package or the project defines. Thus the team that operates the factory controls its shape, and the other teams control its content.

## The factory as code

Each part of the factory is a file that a team owns, reviews and versions:

| File | Owner | Content |
|---|---|---|
| `factory.yaml` | The team that operates the factory | The loops, the steps, and the packages that each step requires |
| `contract.yaml` | The team that owns the package | The components of the package, and the steps that they extend |
| `apm.yml` | The project | The packages that the project installs |
| `apm.lock.yaml` | APM | The installed version of each package, and the order of the packages |

Thus a change to the factory is a change to a file:

- To change the shape of the factory, the team that operates it changes `factory.yaml`.
- To change what a step does or checks, the team that owns the package publishes a new version of the package.
- To add or remove a component, the project adds or removes one line in `apm.yml`.

Each of these changes has an author, a review and a version. The lockfile makes sure that two installations of the same project give the same factory.

## How it works

1. You define the loops and steps of your factory in a `factory.yaml`, or you install a package that contains one.
2. Other teams publish packages. You install the packages with APM, the Agent Package Manager. A package can contain a contract.
3. The engine reads the contract of each installed package. It makes sure that each package that a contract or a step requires is installed.
4. When a step starts, the engine collects all `extends` entries that have the address of that step. It puts the skills and instructions that these entries name into a step brief, together with the tools that they need. The harness that starts the agent gives the brief to the agent.
5. The agent does the work of the step.
6. When the step ends, the engine runs the validators that these entries name.
7. If no blocking validator failed, the engine runs the judges.
8. The gate passes or fails. The report shows each finding with its package and its check.

### Example contract

A contract has two parts. `components` says what the package contributes. A component is a skill, an instruction, a validator, a judge, or an approval. `extends` says which steps the package extends, and `with` which components.

The type of a component decides where it acts. The agent loads a skill or an instruction before the work of the step. A validator or a judge runs at the gate after the work. An approval is the decision of a person at the gate. Validators, judges, and approvals are the checks of the gate.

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

The factory did not change. No agent had to call a skill, and no one wrote code for this package.

### What a package needs

A contract also says what the package needs from the factory that installs it. The contract of the `go-tdd` package shows the two fields:

```yaml
apiVersion: fgc/v1alpha1
kind: Contract
package: go-tdd

requires: [spec-as-code]

components:
  go-tdd-implement:
    type: instruction
    tools: ["Bash(go *)", "Bash(gofmt *)"]
```

- **`requires` names the packages that this package depends on.** The plan and the tests of `go-tdd` refer to the use cases that `spec-as-code` writes. If `spec-as-code` is not installed, the engine reports a configuration error and no step starts.
- **`tools` names the tools that the agent needs to follow a skill or an instruction.** The instruction tells the agent to run the Go toolchain. The engine puts these tools into the brief of each step that loads the instruction. The team that operates the factory decides in the harness which tools an agent gets.

Thus a package brings each thing that it needs to work. The team that operates the factory does not configure the tools of a step for each new package.

### A factory from packages

A package can contain a `factory.yaml`. Such a package defines a factory: its loops, its steps, and the packages that each step relies on. This is the factory of [Baukasten Factory](https://github.com/teoeter/baukasten-factory), from its [`go-factory`](https://github.com/teoeter/baukasten-factory/blob/main/packages/go-factory/factory.yaml) package:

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

A project installs the factory and the packages that the factory is built from. The project has no `factory.yaml` of its own:

```yaml
# apm.yml
dependencies:
  apm:
  - ./packages/go-factory     # the loops and steps
  - ./packages/spec-as-code   # writes the specifications and checks them
  - ./packages/go-tdd         # plans, implements and verifies the code
  - ./packages/code-review    # reviews the change as a whole
  - ./packages/sign-off       # asks a person before release
```

| Package | Extends | With |
|---|---|---|
| [`go-factory`](https://github.com/teoeter/baukasten-factory/tree/main/packages/go-factory) | No step. It defines the steps | The factory definition |
| [`spec-as-code`](https://github.com/teoeter/baukasten-factory/tree/main/packages/spec-as-code) | `outer/specify`, `inner/verify`, `outer/review` | A skill to write specifications, validators for their structure, judges for their wording |
| [`go-tdd`](https://github.com/teoeter/baukasten-factory/tree/main/packages/go-tdd) | `outer/plan`, `inner/implement`, `inner/verify`, `outer/build`, `outer/review` | Instructions to plan, implement and verify, with the Go toolchain as their tools. Validators that run the tests |
| [`code-review`](https://github.com/teoeter/baukasten-factory/tree/main/packages/code-review) | `outer/review` | An instruction to review the change and a judge that gives a score to the code |
| [`sign-off`](https://github.com/teoeter/baukasten-factory/tree/main/packages/sign-off) | `outer/release` | The approval of a person |

Each package is a unit that you can add or remove:

- A team that wants no person in the loop does not install `sign-off`. The release gate then has no approval, and the factory runs to the end.
- A team with security rules adds its own package, for example with checks at `outer/review`. The factory does not change.
- The factory names the packages that it cannot work without. If you remove `go-tdd`, the engine reports a configuration error, because three steps require it.

The engine uses the `factory.yaml` of the project if there is one. If there is none, it uses the `factory.yaml` of the installed package that contains one.

### Step rules

- **A package contributes only what it contains.** Each skill or instruction in `components` must be a file in the same package. If the file is not there, the engine rejects the contract.
- **Components add up.** If two packages extend one step, the agent gets the two sets. A package cannot remove or replace the components of a different package.
- **A component applies to its step only.** The engine puts a skill or an instruction into the brief of the step that the `extends` entry names. It does not put it into the brief of a different step. The same is true for the tools that a skill or an instruction needs.

### Gate rules

- **The order is deterministic.** The same installed packages always give the same skills, instructions, and checks in the same sequence.
- **Validators run before judges.** If a blocking validator fails at a gate, the engine does not run the judges of that gate. Thus it does not use model calls on artifacts that have a wrong structure.
- **An approval comes last.** The engine asks for the approval of a person only if no blocking validator or judge failed at that gate. While the approval is missing, the gate is pending: it did not pass and it did not fail. An approval is for the content that the files have at that time. If a file changes, the engine asks again.
- **A gate fails closed.** A check fails if it stops with an error, takes too long, or gives a result that the engine cannot read. A check that finds no artifacts also fails, unless its `extends` entry says `on_empty: skip`.
- **A check blocks or warns.** Each `extends` entry sets `on_fail` for its checks. A failed check with `block` fails the gate. A failed check with `warn` only shows in the report.
- **An unknown address is not an error.** If an `extends` entry points to a step that your factory does not have, the engine skips the entry. Each report shows a warning for the skipped entry. Thus one package can work in different factories.
- **A step can require packages.** A gate with no checks passes. If your factory relies on a package at a step, write the name of the package under `requires` for that step. If that package is not installed, or adds no blocking check to the gate of the step, the engine reports a configuration error.

> **Security:** a validator is a command from an installed package, and it runs on your machine. A skill or an instruction from a package changes what the agent does in a step, and it can name tools that the agent needs. Install only packages that you trust.

## What FGC is not

- **Not a replacement for skills.** A package still ships skills. FGC adds the part that a skill cannot say: where in the loop the package applies.
- **Not a runtime guardrail.** FGC checks the artifacts of a step. It does not check each tool call of an agent.
- **Not a skill evaluator.** FGC does not test the quality of a skill.
- **Not a workflow engine.** FGC says what an agent loads for a step and what checks the result. It does not start the agent, and it does not control how loops repeat.
- **Not a way to change the shape of a factory from the outside.** One `factory.yaml` defines the loops and steps. A package with a contract extends the steps that exist. It does not add steps or loops.

## Status

| Part | State |
|---|---|
| Pattern and contract format | Draft, `fgc/v1alpha1` |
| Contract schema | Available |
| Reference engine | In development, in [Baukasten Factory](https://github.com/teoeter/baukasten-factory) |
| Component type `approval`, for the decision of a person at a gate | Available |
| A factory as a package, with `requires` for the packages that a step relies on | Available |
| `requires` and `tools` in a contract | Available |
| Example factory from packages: `go-factory`, `spec-as-code`, `go-tdd`, `code-review` and `sign-off` | Available, in [Baukasten Factory](https://github.com/teoeter/baukasten-factory) |

These questions are open:

- Can the team that operates the factory limit which packages extend which step?
- Does a component that a package attaches to a step also apply to the loop inside that step?
- How can a package work in a factory that uses different names for its steps?

## Learn more

- [Pattern and format reference](docs/federated-gate-contracts.md)
- [Contract schema](schemas/contract.schema.yaml)
- [Factory schema](schemas/factory.schema.yaml)
- [Baukasten Factory](https://github.com/teoeter/baukasten-factory): a working factory with the reference engine and five packages
- [Run the factory with its packages](https://github.com/teoeter/baukasten-factory/blob/main/docs/run-the-factory.md)
