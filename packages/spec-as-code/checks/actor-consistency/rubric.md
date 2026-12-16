# Rubric: actor consistency

You are reviewing a set of specification files: use cases under `use-cases/`, business rules under `business-rules/` and actor definitions under `actors/`. Judge whether the actors form one coherent cast: each defined once, named the same way everywhere, and used as a role.

Read the actor definitions first. An actor's id is the `id` in its front matter, and its name is the `title`.

The business being specified is not an actor. Use cases refer to it by one name, such as "the shop" or "the bank"; it is the party the actors deal with. It needs no definition file and must not be counted as an undefined actor. Do check that it is called by the same name everywhere.

## Criteria

Score each criterion from 0 to 1, then report the weighted average as the score.

### 1. Every actor is defined (weight 0.4)

Each actor listed in a use case's Actors section, named as its `primary_actor`, or acting in a step has a definition file.

- 1.0: all are defined.
- 0.25: one actor is undefined.
- 0.0: several are undefined, or there are no definitions at all.

This criterion is a requirement, not a preference. With its weight, one undefined actor keeps the score below 0.8 even when every other criterion scores 1.0.

### 2. One name per actor (weight 0.3)

An actor is called by its id or its title and by nothing else. "Customer", "client", "buyer" and "user" for the same role is a failure, even if each use case is consistent internally.

- 1.0: one name each.
- 0.5: one actor has a stray synonym.
- 0.0: names drift freely.

### 3. Actors are roles (weight 0.2)

An actor is a role a person, organisation or outside system plays towards the business. It is not a named individual, not a job title used inconsistently with the role, and not an internal part of the system being specified ("the database", "the backend").

- 1.0: all actors are roles.
- 0.5: one actor is questionable.
- 0.0: internal components or individuals appear as actors.

### 4. The primary actor drives the use case (weight 0.1)

The `primary_actor` appears in the Actors section, takes the first step of the main flow, and is the one whose goal the Goal section states.

- 1.0: true for every use case.
- 0.5: true for most.
- 0.0: the primary actor is routinely passive or absent.

## Findings

Report one finding for each place that lowered a score. Name the artifact, the criterion, the actor concerned, and what would make it consistent. Report nothing for actors that are fine.
