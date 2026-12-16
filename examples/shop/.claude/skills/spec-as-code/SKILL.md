---
name: spec-as-code
description: Use when asked to write, extend or revise a specification, requirement, use case, business rule or actor for a system. Produces one Markdown file per use case, business rule and actor under specs/, in fixed templates that the software factory checks at its gates.
---

# Spec as code

A specification here is a set of small Markdown files under `specs/`, one concept per file. Files have stable ids, so use cases can cite business rules and reviewers can diff a requirement like code.

## Where things go

| Concept | File | Id |
|---|---|---|
| Use case | `specs/use-cases/UC-001-place-order.md` | `UC-` + three digits |
| Business rule | `specs/business-rules/BR-001-minimum-order-value.md` | `BR-` + three digits |
| Actor | `specs/actors/customer.md` | lower-case name with hyphens |

The file name starts with the id, followed by a short slug. Take the next free number; never reuse or renumber an id.

## How to write a spec

1. Read the existing files in `specs/` first. Reuse the actors and rules that are already there.
2. Start every file from its template in `templates/`: `use-case.md`, `business-rule.md`, `actor.md`. Keep the headings and their order.
3. Write the use case. One use case is one goal of one primary actor.
4. Give each rule the use case depends on its own business rule file, then cite it by id under "Business rules".
5. Define every actor the use case names in `specs/actors/`, and use that exact name everywhere.

## Writing rules

- **Business language only.** Describe what the actor wants and what the business does in response. Leave out screens, buttons, databases, services, APIs and status codes. Write "The shop confirms the order", not "The API returns 201".
- **Main flow as numbered steps.** Each step is one sentence with one actor doing one thing, or the business responding. The steps describe the path where everything goes right.
- **Alternative flows point at a step.** Label them with the step they branch from: `2a.` branches from step 2.
- **Preconditions and postconditions are states.** They say what is true before and after, not what someone does.
- **A business rule is one statement.** It holds regardless of which use case applies it. If it needs "and", it is probably two rules.
- **Actors are roles.** "Customer", not "Maria". A system the business talks to is an actor too, named for what it does for the business: "payment provider".
- **The business itself is not an actor.** Give it one name, such as "the shop", and use that name in every step where it responds.
- **One word per thing.** If the rules say "order" and "dispatched", the use cases say "order" and "dispatched" too.

## Before you finish

The factory checks these files. Two checks are deterministic and run while you work; two are scored by a reviewer model before the change is accepted.

- Every use case has `id`, `title` and `primary_actor` in its front matter. It has one first-level heading, and that heading starts with the id.
- Every use case has the sections Goal, Actors, Preconditions, Main flow, Postconditions and Business rules, in that order. Alternative flows is optional and sits between Main flow and Postconditions.
- The main flow has at least one numbered step.
- Every business rule a use case cites is written as `BR-` and three digits and has a file in `specs/business-rules/`. Every file there has such an id, and no two files share one.
- No implementation terms appear anywhere.
- Every actor named in a use case has a file in `specs/actors/` and is called by the same name throughout.
