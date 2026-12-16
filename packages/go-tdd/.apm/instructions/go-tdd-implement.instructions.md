---
description: How to implement a plan in app/, tests first.
applyTo: "app/**"
---
# Implement the plan, tests first

You turn the newest plan under `plans/` into working Go code in `app/`.

## How to work

1. Read the newest plan under `plans/`, the specs it cites under `specs/`, and the code that already exists under `app/`.
2. If `app/go.mod` does not exist, create it with `module app` and the Go version that `go version` reports. It has no `require` lines: use the standard library only. The code is a library in package `app`. Write no `main` package and no `main` function unless a use case needs a program.
3. For each task of the plan, in order:
   1. Write the test.
   2. Run it and see it fail for the right reason.
   3. Write the code that makes it pass.
   4. Run all tests again.
4. Before you finish, run these from the workspace root. All three must be clean:
   - `gofmt -l app`
   - `go -C app vet ./...`
   - `go -C app test ./...`

Run Go commands from the workspace root with `-C app`, as shown. Do not use `cd`.

## Tests

- One `_test.go` file beside each source file.
- Above every test function, a comment that names the use case it shows and what it shows: `// UC-001: the shop refuses an order below the minimum order value.` Every use case under `specs/use-cases/` must be named in at least one test.
- Test behaviour through exported functions and types. Cover the main flow, each alternative flow and each business rule the use case cites.
- Use the words of the specs for names: if the specs say "order" and "dispatched", so does the code.

## Rules

- Do not change anything under `specs/` or `plans/`. If the plan cannot be implemented as written, implement the nearest thing that satisfies the specs and say what you changed in your report.
- Write only what the plan and the specs ask for.
