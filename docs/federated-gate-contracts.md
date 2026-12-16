# Federated Gate Contracts (FGC)

Federated Gate Contracts is an architecture pattern and a file format for building a modular software factory. One team predefines the factory as loops and steps. Other teams ship reusable packages whose components extend those steps, so everything the factory can do comes from the packages installed into it.

- **The pattern:** the factory owns the steps and their gates and ships no components of its own. It publishes its loops and steps as addresses. Every installed package may extend any step through a contract: it gives skills and instructions to the step's work and attaches validators and judges to the step's gate.
- **The format:** a `contract.yaml` at the root of a package, specified by [`schemas/contract.schema.yaml`](../schemas/contract.schema.yaml). Its version identifier is `fgc/v1alpha1`.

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
2. **The factory's shape is fixed.** A package extends steps that exist. It cannot add, remove or reorder steps or loops, so the team that operates the factory keeps control of its structure.
3. **Packages own what they contribute.** A check lives in the package that understands the artifact, beside the skill that produces it. Both are owned and versioned by the team that owns that knowledge, and a package can contribute only components it ships.
4. **Contracts federate.** Each package declares in its contract which steps it extends. What a step loads and what its gate runs is the union of what every installed contract addresses to it. No central registry lists them.
5. **Extension is additive.** A package adds to a step. It cannot remove or replace what another package contributes there.
6. **Resolution is deterministic.** Packages are visited in lockfile order, entries of `extends` in file order, component ids in listed order. The same installation always yields the same plan.
7. **Deterministic before probabilistic.** Validators run first. Judges run only when every blocking validator at that gate passed, so model calls are not spent on artifacts that the same gate found structurally wrong.
8. **Gates fail closed.** A check that crashes, times out or returns an unreadable verdict counts as failed. So does a check that finds no artifacts, unless its entry in `extends` declares `on_empty: skip`. A gate with no checks passes, so a factory can name the packages a step relies on (`requires`): the gate then cannot pass because a package went missing.

"Federated" names rule 4: authority over a step and its gate is shared among independent packages, and each keeps ownership of its own contribution.

## Roles

| Role | Responsibility |
|---|---|
| Host | The factory engine, run by the team that operates the factory. Defines loops and steps, discovers contracts, resolves what each step loads, resolves and runs gates, reports verdicts |
| Package | An installable unit (here, a Microsoft APM package), published by the team that owns the knowledge. Ships its components and one contract for the host |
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
| `components.<id>.type` | `skill`, `instruction`, `validator`, `judge` or `approval`. The type decides where the component acts: a skill or an instruction is loaded before the step's work, a validator, a judge or an approval is decided at the step's gate |
| `components.<id>` of type `skill` | The skill `<id>` of the package: `.apm/skills/<id>/SKILL.md`. Carries no further fields |
| `components.<id>` of type `instruction` | The instruction `<id>` of the package: `.apm/instructions/<id>.instructions.md`. Carries no further fields |
| `components.<id>.artifacts` | Validators, judges and approvals only. Globs, from the workspace root, for the files the check reads or, for an approval, the files the person signs off. Not absolute, and no `..` segment |
| `components.<id>.run.exec` | Validator command, run from the package root. Required for validators |
| `components.<id>.judge.rubric` | Rubric file inside the package. Required for judges |
| `components.<id>.judge.threshold` | Lowest passing score, 0 to 1. Default 0.8 |
| `extends[].loop`, `extends[].step` | The address of the step the entry extends |
| `extends[].with` | Ids of components this step gets. At least one |
| `extends[].on_fail` | `block` (default) fails the gate when a check in `with` fails; `warn` only reports. Allowed only when `with` names a validator or a judge |
| `extends[].on_empty` | What happens to a check in `with` whose globs match no file: `fail` (default) or `skip`. Allowed only when `with` names a validator or a judge |

The schema is the normative definition. A full example is the [`spec-as-code`](../packages/spec-as-code/contract.yaml) package.

### Extending a step

The skills and instructions in `with` are resolved for a step before its work starts. The host collects every entry of `extends` addressed to the step, in the same order it uses for checks, and gives the result to the agent that does the work:

- An **instruction** is placed in the agent's context in full.
- A **skill** has its `SKILL.md` placed in the agent's context, and the skill's folder stays readable at its path, so the agent does not have to decide to call it.

Four rules keep this predictable across teams:

- **Own components only.** An id resolves inside the package that ships the contract. A package cannot contribute another package's skill.
- **Additive.** The step gets the union of what every installed package gives it. A skill or an instruction reached twice in the same package at the same step is loaded once. Nothing overrides or removes anything else.
- **Scoped to the step.** A skill or an instruction is loaded for the step its entry addresses and for no other step.
- **Exact address.** An entry addressed to a step that runs another loop (such as `outer/build`) does not reach the steps of that loop. To extend `inner/implement`, address `inner/implement`. A step that runs a loop does no work of its own, so skills and instructions addressed to it are skipped with a warning; checks in the same entry still run at its gate.

The host that resolves the skills and instructions does not have to be the program that runs the agent. The reference engine resolves a step into a step brief (the instructions and skills, in order, with their content) and the harness that launches the agent loads it. No harness ships with this repository yet. Until one loads the brief, a skill or an instruction is declared and resolved but has no effect at run time.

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

## What a host must do

A host conforms to FGC `v1alpha1` when it:

1. Discovers contracts from installed packages only, in lockfile order.
2. Rejects a contract that does not satisfy the schema or breaks one of the five rules in the schema's header: an entry of `extends` names a component the contract does not define, its `package` is not the package's name, a rubric is not a file in the package, it declares a skill or an instruction the package does not ship, or `on_fail` or `on_empty` stands on an entry that names no validator or judge. A rejected contract is a configuration error, and no gate runs until it is resolved.
3. Skips, with a warning, an entry of `extends` whose `(loop, step)` does not exist in its factory, and skills and instructions addressed to a step that runs another loop. It shows these warnings in every report, not only when the installation is validated.
4. Before a step's work starts, resolves the skills and instructions addressed to that step, in lockfile, entry and listed order, each once per package, and hands exactly that set to whatever launches the agent doing the step.
5. Does not load, on account of an entry of `extends`, a skill or an instruction in any step other than the one the entry addresses.
6. Lets no package remove or replace what another package contributes.
7. Runs a check at most once per gate per package, and applies `block` when one check is bound under both policies.
8. Runs validators before judges and skips judges when a blocking validator failed.
9. Treats errors, timeouts and unreadable verdicts as failures, and an empty artifact set as a failure unless the entry declares `on_empty: skip`.
10. Fails the gate when any check under `on_fail: block` failed, and reports every finding with its package and check id.
11. Matches artifacts inside the workspace only, and never under `apm_modules/` or `.git/`.
12. Reports a configuration error when a package that a step names under `requires` contributes no blocking check to that step's gate.
13. Asks for an approval only when no check under `on_fail: block` at that gate failed, and reports the gate as pending, neither passed nor failed, while an approval under `on_fail: block` is missing.
14. Binds an approval to the content of the check's artifacts. After any change to them the approval no longer counts.
15. Never lets the agent that does a step's work record an approval.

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

## Building a factory from packages

Because a package can extend any step, what a factory does can be split across teams and packages:

| Package, owned by | Extends | With |
|---|---|---|
| `spec-as-code`, a product team | `outer/specify`, `inner/verify`, `outer/review` | A skill for writing specs, validators for their structure, judges for their wording |
| A security package, the security team | `outer/plan`, `outer/review` | Threat-modelling instructions for planning, checks on the change at review |
| A house-rules package, architecture | `inner/implement`, `inner/verify` | Coding instructions for the agent, validators for the conventions they describe |

The first row is the example package in this repository. The other two are illustrations of how further teams would plug in. An enterprise can publish such packages on a private registry or an open one. A team that runs a factory picks the components it needs by installing packages, and gets the guidance that shapes the work and the checks that verify it in one versioned unit.

## Open questions

- **Restricting who may extend a step.** In `v1alpha1` the set of installed packages is the allow-list: any installed package may extend any step. Whether the factory definition should be able to limit a step to named packages is not decided.
- **Reaching into a nested loop.** An entry of `extends` addresses one step exactly. Whether an entry on a step that runs a loop should also apply to that loop's steps is not decided.
- **Isolation.** Skills and instructions are loaded into the step's shared context. Whether a package can ask for its skill to run in an isolated context is not decided.
- **Portable addresses.** An entry of `extends` names a loop and a step by the ids one factory chose, so a factory with other ids gets none of the package's components. Standard step names, or a map in the factory definition from a package's addresses to its own, are not decided.
- **Operator overrides.** `on_fail`, `on_empty` and a judge's threshold belong to the package. Whether the team that operates a factory can change them for that factory is not decided.

## What FGC is not

- Not a replacement for skills. A package still ships them. FGC adds what a skill cannot express: where in the loop the package applies.
- Not a runtime guardrail. It checks the artifacts a step produced, not individual tool calls made by an agent.
- Not a skill evaluator. It does not test whether a skill is well written.
- Not a workflow engine. It says what a step loads and what checks its result. It does not launch the agent or decide how loops iterate.
- Not a way to reshape the factory. A package extends existing steps. It does not add steps or loops.

## Status

`v1alpha1`, draft. The format may change. The design and its open risks are recorded in the [design spec](superpowers/specs/2026-12-16-factory-contracts-design.md).
