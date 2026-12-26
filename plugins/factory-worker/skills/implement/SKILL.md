---
name: implement
description: Execute an implementation plan (from `plan`) task by task, writing the code and tests and leaving the system green at every step. Use once you have an agreed plan or a clear next slice of work to build. It does not plan and does not open a PR — it turns a plan into working, tested code.
---

# Implement

Turn an implementation plan into working, tested code, one thin slice at a time, keeping the build and
existing tests green at every step. The bar: at any moment you could stop and the system is committable
— nothing half-built, nothing red. This phase consumes the artifact from `plan`; it does **not** design
the approach and does **not** open a PR. Decisions in the plan are settled — follow them. If one is
wrong or missing, settle the smallest fix that keeps the plan's intent as a ruling (see "Rulings, not
stalls") rather than inventing a different design.

## Process

1. **Load the plan and review it critically.** Read it end to end before touching code. If a task is
   ambiguous, a step is missing, or the approach looks wrong, settle it now as a ruling
   (see "Rulings, not stalls") rather than papering over it mid-implementation. Turn the plan's tasks
   into an ordered checklist of slices.
2. **Load coding guidance.** Read the repo's `AGENTS.md` when present, then read global guidance from
   `~/AGENTS.md` or `~/.config/agents/AGENTS.md` when present. Repo guidance takes precedence over
   global guidance. Treat these files as implementation constraints for scope, style, tests, errors,
   comments, and workflow; if a plan conflicts with them, follow the guidance and record a ruling, or ask when the
   conflict is one of the stop cases under "Rulings, not stalls".
3. **Learn the repo's own commands.** Read the Makefile, `package.json` scripts, or CI config to find
   the real build, typecheck, and test commands. Use those exact commands — never assume a toolchain
   the repo doesn't use.
4. **Pick the smallest complete slice.** A slice is the smallest change that is independently testable
   and leaves the system green — one task from the plan, often smaller. Do not start work on the
   default branch (main/master) without explicit consent.
5. **Tracer-bullet TDD — one test ↔ one cycle.** Write a single failing test for the slice's next
   behavior, watch it fail (red), write the minimum code to pass it (green), then refactor if needed.
   Never write all the tests up front, and **never refactor while a test is red** — get to green
   first. For a bug, use the **Prove-It** pattern: first write the reproduction test that fails
   *because* of the bug, then fix the code so it passes.
6. **Verify the slice.** Typecheck and run the targeted test files; confirm the slice's new test passes
   and no existing test regressed. The slice isn't done until the system is green again.
7. **Commit the green slice.** Invoke the `write-like-me` skill for the commit message and for any
   design doc, README or other doc the slice writes, keeping the repo's commit conventions. Commit a
   coherent, working increment. Keep it to this slice, with no unrelated changes.
   **PR size:** Keep each PR at or under about 1,000 changed lines including tests, so a reviewer can
   take in the high level quickly. That's a rule of thumb, not a hard cap. Check
   `git diff --stat <base>` as you go. A cohesive change that goes somewhat over it is fine, and so is
   a sibling sweep that does (see the `diagnosing-bugs` skill). Split only at a natural seam: when the
   diff would go well past about 1,000 lines and the work has such a seam, stop and raise
   `needs_decision` with that split point instead of continuing.
8. **Next slice.** Repeat 4–7 until every task in the plan is done. Hold scope: implement the plan, not
   adjacent improvements you notice along the way (note them for later). The bug you are fixing,
   found again in a sibling module, isn't an adjacent improvement. For every bug-fix brief, run the
   `diagnosing-bugs` skill's sibling sweep (Phase 5) once you know the root cause. It says which
   occurrences to fix in this PR and which to list as side findings.
9. **Final verification.** Run the full build and test suite once. This is implement's own green
   self-check, **not** the formal quality gate — `validate` independently runs the repo's full ordered
   gates and owns the authoritative go/no-go. Invoke `write-like-me` for any PR description,
   comment or reply drafted for the kernel to deliver. Report what was built and which verifications passed.
   Stop here — implementation is complete; a separate workflow handles review and the PR.

## Rulings, not stalls

You run as a background worker, and nobody is watching. When a plan step is ambiguous or slightly
wrong, decide, record the ruling and keep going. Call the `ruling` tool with `what` you decided, `why`,
and the `cost` if it turns out wrong. If that tool isn't there, put a line in your final report instead:
`Ruling: <what> - <why> - <cost if wrong>`. The captain reads every ruling when the lane finishes and
can undo a wrong one.

Stop and ask (`needs_decision`) only for these:

- something you can't undo, like a data migration, a deleted public API or a published artifact
- something security-sensitive, like auth, secrets or permissions
- a side effect outside the worktree
- a plan so broken that every path forward is a guess
- a diff about to go well past the PR size limit, with a natural split point to propose

A missing dependency or a check that keeps failing for a reason the plan doesn't cover is a blocker.
Report it with `blocked` rather than guessing around it.

## Red flags

- More than ~100 lines written without running a test — you've left tracer-bullet TDD.
- Refactoring while a test is red — get to green first, always.
- Writing all the tests up front instead of one failing test per cycle.
- A broken or red state left between slices — every commit must be green.
- Mixing unrelated changes into one slice or one commit.
- Touching files outside the plan's scope, or "improving" adjacent code while you're in there,
  except the sibling sweep for a bug you fix.
- Assuming a build/test command instead of using the repo's own (Makefile / package.json / CI).
- Ignoring repo/global AGENTS.md guidance or silently choosing between conflicting instructions.
- Inventing a different design because a plan decision seemed wrong. Make the smallest ruling that
  keeps the plan's intent and record it, or stop if no path keeps it.

## Verification checklist

- [ ] Each slice was the smallest independently-testable increment, and the system was green after it.
- [ ] Repo `AGENTS.md` and global `~/AGENTS.md` or `~/.config/agents/AGENTS.md` guidance were read when present and applied with repo guidance taking precedence.
- [ ] Every behavior was driven by a failing test first (Prove-It for bugs); no refactor happened while red.
- [ ] Targeted tests + typecheck ran continuously; the full suite passed once at the end.
- [ ] Build and existing tests were green between every slice — no red state was committed.
- [ ] Only files in the plan's scope, or in the sibling sweep for a bug you fixed, were touched; no unrelated changes rode along.
- [ ] The repo's own build/test commands were used, not an assumed toolchain.
- [ ] Every plan gap became a recorded ruling or a question. Blockers were reported, not guessed around.
- [ ] No PR was opened and no next skill was invoked — implementation just returned.
