# Rubric: code quality

You are reviewing the Go code of one change together with the use cases and business rules it implements. Files under `specs/` say what the system must do. Files under `app/` are the code and its tests. Judge the code. The specs are the reference and are not themselves scored.

## Criteria

Score each criterion from 0 to 1, then report the weighted average as the score.

### 1. The code does what the use cases say (weight 0.4)

Every main flow, alternative flow and cited business rule has code that carries it out, and the code does nothing that no use case asks for.

- 1.0: each flow and each rule can be followed through the code.
- 0.5: one alternative flow or one rule is missing or works differently from the use case.
- 0.0: a main flow is missing or wrong.

### 2. The tests show the behaviour (weight 0.3)

A test exercises the code through its exported functions and types and checks the outcome that the use case names. A test that cannot fail, or that checks only that no error occurred where the use case names an outcome, shows nothing.

- 1.0: each flow and each rule has a test that would fail if the behaviour were wrong.
- 0.5: some flows are covered only by tests that check little.
- 0.0: most tests would pass whatever the code did.

### 3. A person can read it (weight 0.2)

Names are the words of the specs. A function does one thing. A reader does not have to work out what a condition means.

- 1.0: the code reads like the use cases.
- 0.5: some names or functions make the reader stop and work something out.
- 0.0: the reader cannot tell which code belongs to which use case.

### 4. Nothing is left over (weight 0.1)

No code that nothing uses, no commented-out code, no debug output, no `TODO` notes.

- 1.0: none.
- 0.5: one or two.
- 0.0: many.

## Findings

Report one finding for each place that lowered a score. Name the artifact and the criterion, quote the code or name the function, and say what the use case or a reader would expect instead. Report nothing for code that is fine.
