---
name: to-tickets
description: Break a plan, spec, or the current conversation into a set of tracer-bullet tickets, each declaring its blocking edges, written as one local file per ticket.
disable-model-invocation: true
---

# To Tickets

Split a plan, spec or conversation into tickets that someone can pick up and build one at a time.
Each ticket is a tracer bullet: a thin slice that works end to end. Each one lists the tickets that
block it. This skill runs after `plan` and stops at local files. It does not build anything and does
not publish the tickets anywhere.

## Process

### 1. Gather context

Work from what is already in the conversation. If the user passes a reference (a spec path, an issue
number or a URL), read it in full, including any comments.

### 2. Read the code

If you haven't looked at the code yet, do it now. Name things in tickets the way the code and docs
already name them, and follow the decisions the repo's docs record for the area you're touching.

If a small refactor would make the work simpler, make it the first ticket.

### 3. Draft the slices

Each slice should:

- Cut a narrow but complete path through every layer it needs (schema, API, UI, tests). Don't slice
  one layer at a time.
- Be demoable or verifiable on its own once it's done.
- Fit in one fresh context window.
- Land as one PR of about 1,000 changed lines or less, including tests. That limit is a rule of thumb
  that keeps PRs small and easy to review. A cohesive change that runs somewhat over is fine. Split
  only where there is a natural seam.

Give each ticket its blocking edges: the tickets that must be done before it can start. A ticket with
no blockers can start right away.

#### Wide refactors

Some changes are one mechanical edit that touches the whole codebase, like renaming a column or
changing a shared type. No vertical slice of that can land green. Split it in three steps instead:

1. Expand: add the new form next to the old one, so nothing breaks.
2. Migrate: move callers to the new form in batches, such as one package or directory per ticket.
   Each batch is blocked by the expand ticket. CI stays green because the old form still exists.
3. Contract: delete the old form once no caller uses it. This ticket is blocked by every migrate
   batch.

If the batches can't stay green on their own, keep the same order but put them on one shared branch.
Add a final ticket that integrates and verifies them, blocked by every batch. Only that ticket has to
be green.

### 4. Check the breakdown with the user

Show the proposed tickets as a numbered list. For each one, give:

- **Title:** a short name.
- **Blocked by:** the tickets that must finish first, if any.
- **Delivers:** the end-to-end behavior this ticket makes work.

Then ask whether the size feels right, whether each blocking edge is real, and whether any tickets
should be merged or split. Revise until the user approves.

### 5. Write the tickets

Write the approved tickets as one file per ticket under `.scratch/<feature-slug>/issues/<NN>-<slug>.md`, numbered from `01` in dependency order (blockers first). Each file's "Blocked by" lists the numbers and titles it depends on. Use the template below: one ticket per file, never a single combined file. Don't publish them to an issue tracker. The user decides where they go next. Invoke the `write-like-me` skill for each ticket's prose. If the name is ambiguous, use any listed copy. They are identical.

## Ticket template

```markdown
# <NN>: <Ticket title>

**What to build:** the end-to-end behavior this ticket makes work, from the user's point of view.
Not a list of changes per layer.

**Blocked by:** the numbers and titles of the tickets that gate this one, or "None".

**Status:** ready

- [ ] Acceptance criterion 1
- [ ] Acceptance criterion 2
```

Leave out file paths and code. They go stale fast. The exception is a prototype snippet that pins a
decision better than prose can, such as a state machine, a schema or a type. Inline only the part
that carries the decision and say it came from a prototype.

## Red flags

- A ticket that changes one layer and can't be verified on its own.
- A blocking edge that doesn't really gate the work.
- A wide refactor forced into one ticket instead of expand, migrate and contract.
- A ticket named with words the code and docs don't use.
- All the tickets in one file, or tickets published to an issue tracker.
