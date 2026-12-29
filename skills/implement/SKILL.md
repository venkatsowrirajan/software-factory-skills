---
name: implement
description: Execute an implementation plan (from `plan`) task by task, writing the code and tests and leaving the system green at every step. Use once you have an agreed plan or a clear next slice of work to build. It does not plan and does not open a PR — it turns a plan into working, tested code, then runs `simplify` and `validate` before it reports complete.
---

# Implement

Turn an implementation plan into working, tested code, one thin slice at a time, keeping the build and
existing tests green at every step. The bar: at any moment you could stop and the system is committable
— nothing half-built, nothing red. This phase consumes the artifact from `plan`; it does **not** design
the approach and does **not** open a PR. Decisions in the plan are settled — follow them. If one is
wrong or missing, settle the smallest fix that keeps the plan's intent as a ruling (see "Rulings, not
stalls") rather than inventing a different design.

The order is fixed: **implement → simplify → validate → `complete`**. Implement builds the slices,
then invokes the `simplify` skill on the diff, then the `validate` skill on the final tree, and only
then reports `complete`.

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
   `needs_decision` with that split point instead of continuing. Otherwise record a ruling and go
   on.
8. **Next slice.** Repeat 4–7 until every task in the plan is done. Hold scope: implement the plan, not
   adjacent improvements you notice along the way (note them for later). The bug you are fixing,
   found again in a sibling module, isn't an adjacent improvement. For every bug-fix brief, run the
   `diagnosing-bugs` skill's sibling sweep (Phase 5) once you know the root cause. It says which
   occurrences to fix in this PR and which to list as side findings.
9. **Final verification.** Typecheck or build once, and run the targeted tests for every package
   or module the branch touched. Don't run the full suite here. After `validate`, every repo gate
   has run across the whole repo on the final tree, in `validate` or as a kernel lane check, and
   `validate` owns the go/no-go, so a full run here would only repeat it.
10. **Simplify.** Invoke the `simplify` skill on the branch's diff. It edits the code but doesn't
    commit. Commit its changes yourself through step 7, as a separate refactor commit with its own
    `write-like-me` message, so a reviewer reads pure refactor. If it changed nothing, there's no
    commit.
11. **Validate.** Invoke the `validate` skill on the final tree, after `simplify`, so its verdict
    covers simplify's edits too. When the verdict is `fail`, act before you complete: fix each entry
    in its Failures list as a slice (steps 5–7), then invoke `validate` again. Leave a failure only
    when you've proved it is red on the base too: run the same command on the merge base, for
    example in a scratch dir filled by
    `git archive $(git merge-base HEAD origin/<base>) | tar -x -C <scratch dir>`, and quote that
    run's output in the report. Without that proof, fix it. A failure you
    can't fix inside the plan is a blocker (see "Rulings, not stalls").
12. **Complete.** Report `complete` with what was built and validate's verdict, taken from its
    Validation section (the verdict, `pass` or `fail`, and the failure count). When the `complete`
    tool has a `validation` field, fill it from that section. When it doesn't, start the summary
    with that section's verdict and failure count. Invoke `write-like-me` for any PR description,
    comment or reply drafted for the kernel to deliver.
    Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping
    commands, output, paths, rulings and the Validation section exact.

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

## Outcomes

Each word is a way this skill can end. The skill graph picks what runs after it.

- done: every plan task is built and committed, and `validate` passed on the final tree after
  `simplify`.

## Red flags

- More than ~100 lines written without running a test — you've left tracer-bullet TDD.
- Running the full suite after each slice or before `validate`. Targeted tests are enough until
  `validate` runs the gates once.
- Mixing unrelated changes into one slice or one commit.
- Touching files outside the plan's scope, or "improving" adjacent code while you're in there,
  except the sibling sweep for a bug you fix.
- Inventing a different design because a plan decision seemed wrong. Make the smallest ruling that
  keeps the plan's intent and record it, or stop if no path keeps it.
- Reporting `complete` before `simplify` and then `validate` ran, or with a FAIL you could have fixed.

## Verification checklist

- [ ] Every behavior was driven by a failing test first (Prove-It for bugs), and every commit was green.
- [ ] Only files in the plan's scope, or in the sibling sweep for a bug you fixed, were touched.
- [ ] Every plan gap became a recorded ruling or a question. Blockers were reported, not guessed around.
- [ ] `simplify` ran, then `validate` ran on the final tree, and its last verdict went into `complete`.
- [ ] No PR was opened.
