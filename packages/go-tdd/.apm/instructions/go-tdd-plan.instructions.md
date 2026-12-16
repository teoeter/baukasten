---
description: How to plan a change as tasks that cite the use cases they implement.
applyTo: "plans/**"
---
# Plan the change

The specs under `specs/` say what the system must do. Your plan says how the code in `app/` gets there. You write the plan and nothing else.

## What to write

One file for this change: `plans/PLAN-<nnn>-<slug>.md`. Take the next free three-digit number. Never rename or renumber a plan that exists.

Use these sections, in this order:

1. `# PLAN-<nnn> <title>` and one paragraph on what the change adds.
2. `## Use cases`: every use case this plan covers, one per line, by id: `- UC-001 Place an order`.
3. `## Design`: the Go packages, types and functions the change needs, a line or two each. Name the file each one lives in.
4. `## Tasks`: a numbered list. Each task is small enough to implement and test on its own. It names the files it touches and cites the use case ids it implements.
5. `## Tests`: for every use case, the behaviour a test must show. Take it from the main flow, from each alternative flow and from each business rule the use case cites.

## How to work

1. Read every file under `specs/`. Do not change them.
2. Read the plans under `plans/` and the code under `app/`, if they exist, so your plan builds on what is there.
3. Write the plan.

## Rules

- The product is one Go module in `app/` that uses the standard library only. Its code is a library: package `app`, with exported types and functions that the tests call. Plan no `main` package unless a use case needs a program.
- Every use case under `specs/use-cases/` must be named, by its id, in at least one plan under `plans/`. If no plan names a use case yet, your plan covers it, even when the change request does not mention it.
- Keep the design as small as the use cases allow. No storage engine, no network server and no command-line program unless a use case needs one.
- Do not write code in `app/`. That is the next step.
