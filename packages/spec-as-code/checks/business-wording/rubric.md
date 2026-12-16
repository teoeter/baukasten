# Rubric: business wording

You are reviewing specification files written for business readers: use cases, business rules and actors. Judge whether a domain expert with no technical background could read them, agree or disagree with every sentence, and find nothing that describes how the software is built.

## Criteria

Score each criterion from 0 to 1, then report the weighted average as the score.

### 1. No implementation terms (weight 0.4)

The text describes what the business does, never how software does it. Implementation terms include: user interface elements (button, screen, page, form, field, dropdown, click); storage and data terms (database, table, record, row, cache, JSON); integration terms (API, endpoint, request, response, HTTP, status code, webhook, queue, service, microservice); and code terms (function, class, flag, null, boolean).

- 1.0: none appear.
- 0.25: one or two slips in otherwise clean text.
- 0.0: steps are routinely written as system mechanics.

A word counts only when it is used in its technical sense. "The customer requests a refund" is business language.

This criterion is a requirement, not a preference. With its weight, one implementation term keeps the score below 0.8 even when every other criterion scores 1.0.

### 2. Steps state intent and response (weight 0.3)

Each main flow step names one actor and what they do or decide, or what the business does in response. A step does not bundle several actions, and it does not describe navigation.

- 1.0: every step is one actor, one action, in the active voice.
- 0.5: some steps bundle actions or hide the actor in the passive voice.
- 0.0: steps read as a description of a screen flow.

### 3. Statements can be agreed or disagreed with (weight 0.2)

Preconditions and postconditions are states that are true or false. Business rules are single statements a domain expert could confirm or reject. Vague wording ("appropriate", "as needed", "fast", "user-friendly", "etc.") makes a statement unverifiable.

- 1.0: every statement is specific enough to check against a real case.
- 0.5: a few vague qualifiers.
- 0.0: most statements cannot be checked.

### 4. One vocabulary (weight 0.1)

The same thing has the same name everywhere: not "order" in one step and "purchase" in the next unless the business distinguishes them.

- 1.0: consistent.
- 0.5: occasional synonyms.
- 0.0: the reader cannot tell whether two words mean the same thing.

## Findings

Report one finding for each place that lowered a score. Name the artifact, the criterion, quote the offending words, and say what a business reader would expect instead. Report nothing for text that is fine.
