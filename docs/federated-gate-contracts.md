# Federated Gate Contracts (FGC)

Federated Gate Contracts is an architecture pattern and a file format for building a modular software factory. One team predefines the factory as loops and steps. Other teams ship reusable packages whose components extend those steps, so everything the factory can do comes from the packages installed into it.

- **The pattern:** the factory owns the steps and their gates and ships no components of its own. It publishes its loops and steps as addresses. Every installed package may extend any step through a contract: it gives skills and instructions to the step's work and attaches validators and judges to the step's gate.
- **The format:** a `contract.yaml` at the root of a package, specified by [`schemas/contract.schema.yaml`](../schemas/contract.schema.yaml), and a `factory.yaml` that defines the loops and steps, specified by [`schemas/factory.schema.yaml`](../schemas/factory.schema.yaml). The version identifier of both is `fgc/v1alpha1`.
- **The factory is a package too.** A `factory.yaml` can be a file of the project or the content of a package. A complete factory is then a set of installed packages: one that defines the steps and one for each thing the factory can do.

![An APM package extends a step of a software factory and attaches its checks to the gates](diagrams/factory-apm-contract.svg)

## The problem

In an enterprise, one team runs the software factory and many other teams own the knowledge it has to apply. Security knows what a safe change looks like, architecture owns the house rules, a product team knows what a good use case contains. Each of them can already package that knowledge as agentic primitives (skills, instructions, rubrics) and publish it for everyone to install.

Installing a package does not make it take part in the loop. A skill is passive: it acts only when something uses it. To make another team's package act at a given point in the factory, there are three options today, and none of them scales across teams:

- **Rely on the agent to call the skill.** Whether it runs depends on the model noticing that it applies. A gate that runs only some of the time is not a gate.
- **Keep the knowledge in context.** It is then loaded in every step, including those it has nothing to say about, where it competes with everything else in the window. The agent can still ignore it.
- **Write harness code that loads the skill at the right gate.** This is reliable, but the factory team writes and maintains it. Every new package means a change to the factory, and the package's author can neither ship nor version that wiring.

What is missing is a way for the package itself to say where in the loop it applies.

FGC supplies that. The factory publishes its loops and steps as stable addresses. A package ships a contract that attaches what it owns to those addresses. The host reads the contracts of all installed packages and applies each package's components at the steps it names. A team ships a package once and it takes effect in every factory that installs it and has the steps it names, with no change to the factory and no reliance on an agent's choice.

A package extends a step at both ends, and the type of a component decides which. A skill or an instruction is loaded by the host before the step's work starts. A validator or a judge runs at the gate after it. An entry of `extends` may name components of either kind or of both.

This is what makes the factory modular. The team that operates it defines the frame once. Each feature the factory has (how a use case is written, what a safe change looks like, which house rules apply at review) arrives as a package, owned and versioned by the team that owns that knowledge, and can be installed, upgraded or removed without touching the factory.

## The pattern

1. **Steps and gates are open slots.** The factory defines loops, steps, and one gate after each step. A step has no skills of its own and a gate has no checks of its own. The `(loop, step)` address is the factory's side of the contract.
2. **The factory's shape has one owner.** One `factory.yaml` defines the loops and steps: the project's own, or the one a package ships. A contract extends steps that exist. It cannot add, remove or reorder steps or loops, so the team that operates the factory keeps control of its structure.
3. **Packages own what they contribute.** A check lives in the package that understands the artifact, beside the skill that produces it. Both are owned and versioned by the team that owns that knowledge, and a package can contribute only components it ships.
4. **Contracts federate.** Each package declares in its contract which steps it extends. What a step loads and what its gate runs is the union of what every installed contract addresses to it. No central registry lists them.
5. **Extension is additive.** A package adds to a step. It cannot remove or replace what another package contributes there.
6. **Resolution is deterministic.** Packages are visited in lockfile order, entries of `extends` in file order, component ids in listed order. The same installation always yields the same plan.
7. **Deterministic before probabilistic.** Validators run first. Judges run only when every blocking validator at that gate passed, so model calls are not spent on artifacts that the same gate found structurally wrong.
8. **Gates fail closed.** A check that crashes, times out or returns an unreadable verdict counts as failed. So does a check that finds no artifacts, unless its entry in `extends` declares `on_empty: skip`. A gate with no checks passes, so a factory can name the packages a step relies on (`requires`): the gate then cannot pass because a package went missing.
9. **What a package relies on is declared.** A package names the packages it works only together with (`requires`) and the tools the agent needs to follow its skills and instructions (`tools`). The host checks the first and hands the second to whatever starts the agent. Nobody has to know these things about a package and configure them by hand.

"Federated" names rule 4: authority over a step and its gate is shared among independent packages, and each keeps ownership of its own contribution.

## Roles

| Role | Responsibility |
|---|---|
| Host | The factory engine, run by the team that operates the factory. Defines loops and steps, discovers contracts, resolves what each step loads, resolves and runs gates, reports verdicts |
| Package | An installable unit (here, a Microsoft APM package), published by the team that owns the knowledge. Ships its components and one contract for the host |
| Factory package | A package that ships a `factory.yaml`: the loops and steps, and the packages each step relies on. Published by the team that operates the factory. It may ship a contract as well |
| Contract | The package's `contract.yaml`. Defines the package's components and names the steps they extend |
| Component | One thing a package contributes to a step: a skill, an instruction, a validator, a judge or an approval |
| Skill, instruction | Guidance for a step's work. These are the agentic primitives an APM package ships under `.apm/` |
| Check | A validator (deterministic code), a judge (an LLM scoring against a rubric) or an approval (the sign-off of a person) |
| Extension | An entry of `extends`: it extends the step at one `(loop, step)` address `with` a list of components, and sets the failure policy for the checks among them |
| Step | A unit of work in a loop. It loads the skills and instructions addressed to it before the work starts |
| Gate | The point after a step where the checks addressed to it run |

## The format

A contract has two parts. `components` says what the package contributes. `extends` says which steps the package extends and with which components. A component is defined once and can be named by any number of entries.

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

| Field | Meaning |
|---|---|
| `requires` | Optional. Names of the packages this package works only together with. The host rejects the installation while one is missing |
| `components.<id>.type` | `skill`, `instruction`, `validator`, `judge` or `approval`. The type decides where the component acts: a skill or an instruction is loaded before the step's work, a validator, a judge or an approval is decided at the step's gate |
| `components.<id>` of type `skill` | The skill `<id>` of the package: `.apm/skills/<id>/SKILL.md`. May carry `tools` and no other field |
| `components.<id>` of type `instruction` | The instruction `<id>` of the package: `.apm/instructions/<id>.instructions.md`. May carry `tools` and no other field |
| `components.<id>.tools` | Skills and instructions only. The tools the agent needs to follow the component, as permission rules of the harness that starts the agent, for example `Bash(go *)` |
| `components.<id>.artifacts` | Validators, judges and approvals only. Globs, from the workspace root, for the files the check reads or, for an approval, the files the person signs off. Not absolute, and no `..` segment |
| `components.<id>.run.exec` | Validator command, run from the package root. Required for validators |
| `components.<id>.judge.rubric` | Rubric file inside the package. Required for judges |
| `components.<id>.judge.threshold` | Lowest passing score, 0 to 1. Default 0.8 |
| `extends[].loop`, `extends[].step` | The address of the step the entry extends |
| `extends[].with` | Ids of components this step gets. At least one |
| `extends[].on_fail` | `block` (default) fails the gate when a check in `with` fails; `warn` only reports. Allowed only when `with` names a validator or a judge |
| `extends[].on_empty` | What happens to a check in `with` whose globs match no file: `fail` (default) or `skip`. Allowed only when `with` names a validator or a judge |

The schema is the normative definition. A full example is the [`spec-as-code`](https://github.com/teoeter/baukasten-factory/blob/main/packages/spec-as-code/contract.yaml) package.

### Extending a step

The skills and instructions in `with` are resolved for a step before its work starts. The host collects every entry of `extends` addressed to the step, in the same order it uses for checks, and gives the result to the agent that does the work:

- An **instruction** is placed in the agent's context in full.
- A **skill** has its `SKILL.md` placed in the agent's context, and the skill's folder stays readable at its path, so the agent does not have to decide to call it.

Four rules keep this predictable across teams:

- **Own components only.** An id resolves inside the package that ships the contract. A package cannot contribute another package's skill.
- **Additive.** The step gets the union of what every installed package gives it. A skill or an instruction reached twice in the same package at the same step is loaded once. Nothing overrides or removes anything else.
- **Scoped to the step.** A skill or an instruction is loaded for the step its entry addresses and for no other step.
- **Exact address.** An entry addressed to a step that runs another loop (such as `outer/build`) does not reach the steps of that loop. To extend `inner/implement`, address `inner/implement`. A step that runs a loop does no work of its own, so skills and instructions addressed to it are skipped with a warning; checks in the same entry still run at its gate.

A skill or an instruction can need more than the agent has by default: an instruction that says "run the tests" needs a shell command. The component names these tools under `tools`:

```yaml
components:
  go-tdd-implement:
    type: instruction
    tools: ["Bash(go *)", "Bash(gofmt *)"]
```

The host collects the tools of every skill and instruction of a step, each once, and puts them into the step brief. They apply to that step only, like the component that needs them. An entry is a permission rule of the harness that starts the agent. The format does not define the syntax of a rule, and it does not grant anything: the team that operates the factory decides in the harness which tools an agent gets, and can refuse any of them.

The host that resolves the skills and instructions does not have to be the program that runs the agent. The reference engine resolves a step into a step brief (the instructions and skills, in order, with their content, and the tools they need) and the harness that launches the agent loads it. The reference engine is in the [Baukasten Factory](https://github.com/teoeter/baukasten-factory) repository, and its command `factory produce` is such a harness. Without a harness that loads the brief, a skill or an instruction is declared and resolved but has no effect at run time.

### Requiring a package

Packages meet in the files of the workspace. One package writes use cases under `specs/use-cases/`; another plans from them and names them in its tests. The second package is of no use without the first, and its checks would find nothing to check. It says so in its contract:

```yaml
apiVersion: fgc/v1alpha1
kind: Contract
package: go-tdd

requires: [spec-as-code]
```

The host rejects an installation in which a required package is missing. This is a configuration error, like a contract that breaks the schema: no step starts and no gate runs until it is resolved. `requires` says that a package must be present. It does not install the package and it does not select a version. That is the work of the package manager, where the package can name the same packages as dependencies.

### Validator interface

The host runs `run.exec` in the package root, writes a request to stdin and reads a verdict from stdout.

```json
{"check": "use-case-template", "package": "spec-as-code", "loop": "inner", "step": "verify",
 "workspace": "/abs/project",
 "artifacts": ["specs/use-cases/UC-001-place-order.md", "specs/use-cases/UC-002-cancel-order.md"]}
```

```json
{"pass": false, "findings": [
  {"artifact": "specs/use-cases/UC-002-cancel-order.md", "line": 14, "rule": "missing-section", "message": "Section \"Postconditions\" is missing."}
]}
```

Any language can implement a validator.

### Judge interface

A judge is a rubric plus a threshold. The host sends the rubric and the artifacts to a model and requires a structured verdict: a score from 0 to 1 and a list of findings. The check passes when the score reaches the threshold.

### Approval interface

An approval is the sign-off of a person on the files that `artifacts` selects. It carries no `run` and no `judge`.

```yaml
components:
  release-sign-off:
    type: approval
    description: A person confirms that this change may be released.
    artifacts: ["specs/**/*.md", "plans/*.md", "app/**/*.go"]
```

The host asks for an approval last, when every blocking validator and judge at the gate passed. While the approval is missing, the gate is pending: it has neither passed nor failed, and the step does not go on. An approval counts for the content the files had when it was given. A rejection is a failed check whose finding is the person's reason, so it goes back to the step's work like any other finding.

A package that hooks an approval makes the factory wait for a person at that step. A factory without such a package runs without one. The reference host records decisions with `factory approve`, under `.factory/approvals/` in the workspace.

## The factory definition

A `factory.yaml` defines the loops of a factory and the steps of each loop. The pair of a loop id and a step id is the address that an entry of `extends` names.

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
      - id: build
        loop: inner
        requires: [go-tdd]
      - id: review
        requires: [code-review]
      - id: release

  inner:
    steps:
      - id: implement
      - id: verify
        requires: [go-tdd]
```

| Field | Meaning |
|---|---|
| `name` | The name of the factory |
| `entry` | The loop the factory starts in |
| `loops.<id>.steps[]` | The steps of the loop, in the order they run |
| `steps[].id` | The id of the step. With the loop id it is the step's address |
| `steps[].description` | Optional. What the work of the step is |
| `steps[].loop` | Optional. A loop the step runs before its own gate. Such a step does no work of its own |
| `steps[].requires` | Optional. Names of the packages the step relies on. Each must be installed and must add at least one check under `on_fail: block` to the gate of this step |

The schema is the normative definition. A full example is the [`go-factory`](https://github.com/teoeter/baukasten-factory/blob/main/packages/go-factory/factory.yaml) package.

### Where the definition comes from

The definition is a file of the project or the content of a package:

- **In the project.** A `factory.yaml` at the root of the workspace. The team that works in the project owns the shape of its factory.
- **In a package.** A `factory.yaml` at the root of an installed package. The team that operates the factory publishes and versions the shape like every other package, and each project that installs the package gets the same factory.

The host uses the `factory.yaml` of the workspace when there is one. Otherwise it uses the `factory.yaml` of the one installed package that ships one. When no package ships one, or more than one does, the host reports a configuration error. A factory package can ship a contract as well, for example with instructions that apply to every project that uses the factory.

### Requiring a package at a step

A gate with no checks passes. That is right for a step nobody extends, and wrong for a step whose package was removed or renamed: the step would pass unchecked and nobody would notice. A step names the packages it relies on under `requires`. The host rejects the installation unless each of them is installed and adds at least one blocking check to the gate of that step.

`requires` on a step and `requires` in a contract are the same statement from two sides. The factory says which packages a step cannot do without. A package says which other packages it cannot do without.

## What a host must do

A host conforms to FGC `v1alpha1` when it:

1. Discovers contracts from installed packages only, in lockfile order.
2. Rejects a contract that does not satisfy the schema or breaks one of the six rules in the schema's header: an entry of `extends` names a component the contract does not define, its `package` is not the package's name, a rubric is not a file in the package, it declares a skill or an instruction the package does not ship, `on_fail` or `on_empty` stands on an entry that names no validator or judge, or `requires` names a package that is not installed. A rejected contract is a configuration error, and no gate runs until it is resolved.
3. Skips, with a warning, an entry of `extends` whose `(loop, step)` does not exist in its factory, and skills and instructions addressed to a step that runs another loop. It shows these warnings in every report, not only when the installation is validated.
4. Before a step's work starts, resolves the skills and instructions addressed to that step, in lockfile, entry and listed order, each once per package, and hands exactly that set to whatever launches the agent doing the step.
5. Does not load, on account of an entry of `extends`, a skill or an instruction in any step other than the one the entry addresses.
6. Lets no package remove or replace what another package contributes.
7. Runs a check at most once per gate per package, and applies `block` when one check is bound under both policies.
8. Runs validators before judges and skips judges when a blocking validator failed.
9. Treats errors, timeouts and unreadable verdicts as failures, and an empty artifact set as a failure unless the entry declares `on_empty: skip`.
10. Fails the gate when any check under `on_fail: block` failed, and reports every finding with its package and check id.
11. Matches artifacts inside the workspace only, and never under `apm_modules/` or `.git/`.
12. Reports a configuration error when a package that a step names under `requires` is not installed or contributes no blocking check to that step's gate.
13. Asks for an approval only when no check under `on_fail: block` at that gate failed, and reports the gate as pending, neither passed nor failed, while an approval under `on_fail: block` is missing.
14. Binds an approval to the content of the check's artifacts. After any change to them the approval no longer counts.
15. Never lets the agent that does a step's work record an approval.
16. Uses the `factory.yaml` of the workspace when there is one, and otherwise the `factory.yaml` of the one installed package that ships one. Reports a configuration error when no package ships one or more than one does.
17. Puts the tools of the skills and instructions of a step into the brief of that step, each once, and into the brief of no other step. Grants no tool on its own: which tools an agent gets is decided by whatever starts the agent.

## Package layout

By convention a package keeps each check in its own folder under `checks/`, named after the check id. A validator's folder holds its program; a judge's folder holds its rubric. Skills and instructions sit where APM expects them, under `.apm/`.

```
spec-as-code/
  apm.yml
  contract.yaml
  checks/
    use-case-template/main.go      validator
    rule-references/main.go        validator
    business-wording/rubric.md     judge
    actor-consistency/rubric.md    judge
  .apm/skills/spec-as-code/SKILL.md          skill, given to outer/specify
  .apm/instructions/<name>.instructions.md   optional
```

The contract names the command and the rubric explicitly, so the `checks/` layout is a convention and not a rule of the format. The `.apm/` paths are fixed, because a skill or an instruction is found by its component id.

A factory package has its definition at the root. It needs nothing else:

```
go-factory/
  apm.yml
  factory.yaml
```

## Building a factory from packages

Because a package can extend any step and the factory is a package too, a complete factory is a list of dependencies. The example factory, [Baukasten Factory](https://github.com/teoeter/baukasten-factory), is built from five packages, and the project that uses it has no `factory.yaml` of its own:

```yaml
# apm.yml
dependencies:
  apm:
  - ./packages/go-factory
  - ./packages/spec-as-code
  - ./packages/go-tdd
  - ./packages/code-review
  - ./packages/sign-off
```

| Package | Extends | With | Requires |
|---|---|---|---|
| [`go-factory`](https://github.com/teoeter/baukasten-factory/tree/main/packages/go-factory) | No step: it defines them | The factory definition. Its steps require `spec-as-code`, `go-tdd` and `code-review` | |
| [`spec-as-code`](https://github.com/teoeter/baukasten-factory/tree/main/packages/spec-as-code) | `outer/specify`, `inner/verify`, `outer/review` | A skill for writing specs, validators for their structure, judges for their wording | |
| [`go-tdd`](https://github.com/teoeter/baukasten-factory/tree/main/packages/go-tdd) | `outer/plan`, `inner/implement`, `inner/verify`, `outer/build`, `outer/review` | Instructions for planning, implementing and verifying, with the Go toolchain as their tools. Validators that run the tests | `spec-as-code` |
| [`code-review`](https://github.com/teoeter/baukasten-factory/tree/main/packages/code-review) | `outer/review` | An instruction for the reviewing agent, a judge that scores the code against the specs | `spec-as-code`, `go-tdd` |
| [`sign-off`](https://github.com/teoeter/baukasten-factory/tree/main/packages/sign-off) | `outer/release` | The approval of a person | |

Together they take a change request to specified, planned, tested and reviewed Go code, and wait for a person before release. Each package stays a unit of its own:

- **Remove `sign-off`** and the release gate has no approval: the factory runs without a person.
- **Add a package** of another team, for example a security package with threat-modelling instructions at `outer/plan` and checks at `outer/review`. Neither the factory nor the other packages change.
- **Remove `go-tdd`** and the host reports a configuration error: three steps of the factory require it, and `code-review` does too.

An enterprise can publish such packages on a private registry or an open one. A team picks a factory by installing its package, and gets the guidance that shapes the work and the checks that verify it in versioned units.

## Open questions

- **Restricting who may extend a step.** In `v1alpha1` the set of installed packages is the allow-list: any installed package may extend any step. Whether the factory definition should be able to limit a step to named packages is not decided.
- **Reaching into a nested loop.** An entry of `extends` addresses one step exactly. Whether an entry on a step that runs a loop should also apply to that loop's steps is not decided.
- **Isolation.** Skills and instructions are loaded into the step's shared context. Whether a package can ask for its skill to run in an isolated context is not decided.
- **Portable addresses.** An entry of `extends` names a loop and a step by the ids one factory chose, so a factory with other ids gets none of the package's components. Standard step names, or a map in the factory definition from a package's addresses to its own, are not decided.
- **Tool rules.** An entry of `tools` is a permission rule of one harness. A package that should work under several harnesses has no neutral way to name a tool.
- **Composing the shape.** One `factory.yaml` defines all loops. Whether a factory package can take a loop from another package is not decided.
- **Operator overrides.** `on_fail`, `on_empty` and a judge's threshold belong to the package. Whether the team that operates a factory can change them for that factory is not decided.

## What FGC is not

- Not a replacement for skills. A package still ships them. FGC adds what a skill cannot express: where in the loop the package applies.
- Not a runtime guardrail. It checks the artifacts a step produced, not individual tool calls made by an agent.
- Not a skill evaluator. It does not test whether a skill is well written.
- Not a workflow engine. It says what a step loads and what checks its result. It does not launch the agent or decide how loops iterate.
- Not a way to reshape a factory from the outside. One `factory.yaml` defines the loops and steps. A contract extends existing steps. It does not add steps or loops.

## Status

`v1alpha1`, draft. The format may change.
