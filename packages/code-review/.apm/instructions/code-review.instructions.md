---
description: How to review a change against its specification and repair what the review finds.
applyTo: "app/**"
---
# Review the change

The specs under `specs/` say what the system must do. The code under `app/` was written and tested in the steps before this one. You read the change as a whole, as a reviewer who did not write it, and repair what you find.

## How to work

1. Read every use case under `specs/use-cases/` and the business rules it cites. Then read the code and the tests under `app/`.
2. For each use case, follow its main flow and each alternative flow through the code. Look for:
   - behaviour that the use case describes and the code does not have, or has differently;
   - behaviour in the code that no use case asks for;
   - a business rule that the code applies in one place and not in another;
   - a test that passes without showing the behaviour its comment names.
3. Read the code for a person who must change it next year. Look for:
   - names that differ from the words of the specs;
   - a function that does several things, or a condition that a reader must work out;
   - code that nothing uses, commented-out code, debug output and `TODO` notes.
4. Repair what you found, one finding at a time, with the smallest change that settles it. After each repair, run these from the workspace root. All three must be clean:
   - `gofmt -l app`
   - `go -C app vet ./...`
   - `go -C app test ./...`

Run Go commands from the workspace root with `-C app`, as shown. Do not use `cd`.

## Report

End with a list of what you found and what you did about each finding. Say so when you found nothing: do not invent findings.

## Rules

- Do not change anything under `specs/` or `plans/`. If the specs are wrong, say so in your report.
- Never delete, skip or weaken a test.
- Do not add features, and do not rewrite code that is correct and clear.
