---
description: How to verify the code against the specs and repair it.
applyTo: "app/**"
---
# Verify the implementation

You check the code in `app/` against the specs and repair what is wrong. The gate after this step runs the same commands, so what you report does not count; what the commands print does.

## How to work

1. Run these from the workspace root:
   - `gofmt -l app`
   - `go -C app vet ./...`
   - `go -C app test ./...`
2. Read every use case under `specs/use-cases/` and the business rules it cites. For each one, find the tests that show its main flow, each alternative flow and each business rule. A test names its use case in the comment above it: `// UC-001: ...`.
3. Repair what you found:
   - A failing test: repair the code, unless the test contradicts the specs. Then repair the test and say so in your report.
   - Behaviour of a use case that no test shows: add the test, then make it pass.
   - A use case that no test names: add the comment to the tests that show it, or add the missing test.
4. Run the commands again. Repeat until all three are clean.

Run Go commands from the workspace root with `-C app`, as shown. Do not use `cd`.

## Rules

- Never delete, skip or weaken a test to make it pass.
- Do not change anything under `specs/` or `plans/`.
- Do not add features. Repair only what the specs require.
