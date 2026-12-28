---
name: simplify
description: Reduce complexity in recently changed code — cut needless abstraction, dead code, and duplication; improve names and structure — WITHOUT changing behavior. Quality only; it does not hunt for bugs (use review for that). Use after implementing a chunk of work, before review, or whenever a diff feels more complicated than the problem it solves. Triggers on "clean this up" / "tidy this" / "refactor this" when code already exists; for an underspecified goal with no code yet, use `clarify`.
---

# Simplify

Make a change simpler and clearer without changing what it does. The bar: readable, explicit code over
clever, compact code — would a senior engineer call this overcomplicated? Scope is the **recently
changed code** — the working diff (e.g. `git diff` against the branch point) unless the caller names
files. This is quality-only: it does not hunt for bugs (that's `review`).

## Step 0 — the invariant

**Preserve functionality. Never change what the code does, only how it does it.** Every original
feature, output, and behavior stays intact. If a simplification would alter behavior, it is a `review`
or implementation concern, not a simplification — stop and surface it.

## Scan — three buckets

Look at the changed code for:

- **Structural** — nesting depth ≥ 3, functions longer than ~50 lines, nested ternaries, boolean-flag
  parameters that select behavior, indirection that only forwards a call.
- **Naming** — `data`/`result`/`temp`/`foo`, names that mislead, names that imply something broader or
  different than the thing actually is.
- **Redundancy** — duplicated logic, dead/unreachable code, unused parameters/variables/fields,
  over-abstraction (a helper, wrapper, or interface used in exactly one place), defensive code for
  states an upstream invariant already makes impossible.

## The deletion test

For each abstraction or layer of indirection, ask: would removing it **concentrate** complexity
(then keep it — it's earning its keep) or merely **relocate** it (then remove it — it's not)? A
single-use helper usually relocates; inline it. A wrapper that hides a genuinely complex subsystem
behind a small interface usually concentrates; keep it.

## Two-sided guardrail

Simplifying is a balance, not a race to fewer lines. Pair every "look for" with a "don't":

| Look for | Don't |
|---|---|
| reduce nesting and indirection | introduce a nested ternary or a dense one-liner |
| inline a single-use helper | inline a helper that names a genuinely complex step |
| remove a redundant abstraction | remove a helpful abstraction that organizes the code |
| consolidate duplicated logic | merge unrelated concerns into one function |
| clearer names, fewer obvious comments | make the code harder to debug or extend |

If the "simplified" version is longer or harder to follow, it isn't a simplification — revert it.

## Process

1. **Establish a baseline.** Run the targeted tests for the packages or modules the diff touches, not
   the full suite — or, if there are none or they cannot run, the narrowest available behavior check
   (build, typecheck, or lint) — and confirm it is green before you start. Under `implement`,
   every repo gate still covers the whole repo on the final tree afterwards, in `validate` or as a
   kernel lane check. Never fabricate a green result; if the baseline is already red for
   unrelated reasons, note that and rely on the narrower check.
2. **Understand before changing (Chesterton's Fence).** Work out *why* the code is shaped the way it
   is — a guard, retry, or special case may exist for a real reason. Remove a guard only when its
   premise is verifiable in the code you can see; if confirming it needs reasoning about whether an
   upstream invariant truly holds, leave it and flag for `review`.
3. **One simplification at a time** → re-run that targeted check → keep it only if it stays green;
   revert immediately if not. Tests are necessary but not sufficient: for a change on a path the suite does
   not exercise, reason explicitly about input/output equivalence — error paths, ordering, side
   effects, short-circuit evaluation — before keeping it.
4. **Tests are out of scope.** Never edit a test to make it pass — a breaking test means behavior
   changed, so revert the simplification, not the test. Do not refactor, consolidate, or delete tests
   or fixtures even when they look redundant; that silently weakens coverage.
5. **Keep the simplify diff separate** from feature/fix changes, so a reviewer reads pure refactor.
6. **Verify functionality preserved** at the end: the baseline check is green and you have reasoned
   about any untested paths you touched.

## Suggest-only mode

When the caller asks for suggestions only, as `review-core`'s simplification lens does, run the
scan, the deletion test and the guardrail on the code it names, and change nothing. Don't edit a
file, commit, run the baseline or invoke `validate`. List each simplification you would make with
its `file:line`, what to simplify and the simpler shape. Keep only the ones that keep every
behavior and read more easily. The caller decides how to report them.

## When simplify is the start skill

Most of the time simplify is a step inside `implement` or `pr-fix`, and those skills commit
simplify's edits and check them with `validate`. A cleanup or refactor-only task can start a lane at
simplify instead. Then there's no caller to finish the job, so simplify does:

1. Scope is the code the brief names. With no names, it's the branch's diff against its base.
2. Commit each kept simplification as its own refactor commit. Invoke the `write-like-me` skill for
   each commit message, keeping the repo's commit conventions.
3. Invoke the `validate` skill on the final tree. A failure means a simplification changed
   behavior, so revert that simplification and invoke `validate` again. Don't change tests or code
   outside the simplification to make it pass.
4. Report `complete` with what you simplified and validate's verdict and failure count. Run the
   [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping
   commands, output, paths and the verdict exact.

## Outcomes

Each word is a way this skill can end. The skill graph picks what runs after it.

- done: each simplification you kept left the baseline check green and the behavior unchanged.

## Red flags

- The simplified code is longer, or harder to follow, than before.
- Calling behavior "unchanged" from a passing suite alone, on code the suite does not exercise.
- Running the full suite after each simplification instead of the targeted tests.
- Touching code outside the working diff ("while I'm here…").

## Verification checklist

- [ ] The baseline check is green before and after — never a fabricated green.
- [ ] No test or fixture was edited, consolidated, or deleted.
- [ ] Every removed abstraction or guard passed the deletion test (and Chesterton's Fence for guards).
- [ ] The diff is genuinely clearer — not merely shorter.
