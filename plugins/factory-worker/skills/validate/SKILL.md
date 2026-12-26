---
name: validate
description: Verify a change is ready to ship by checking it against its success criteria and running the repo's own quality gates, then report a pass/fail verdict with the exact failures. Use to decide go/no-go right before shipping — when you want a pass/fail verdict against success criteria and the repo's quality gates (lint/build/test), not a code critique (use `review` for that). It reports — it does not fix (its caller, `implement` or `pr-fix`, fixes the failures) and does not ship.
---

# Validate

Decide whether a change is ready to ship and report the verdict — pass, or fail with the exact
failures someone else can act on. The bar: every success criterion is demonstrably met, and every
quality gate the repo defines is green, each shown by a command or observation rather than asserted.
This skill is a gate, not a fixer: it returns the verdict and its Failures list to the skill that
invoked it (`implement`, or `pr-fix` in a follow-up round), which fixes them. That caller also
decides how the result reaches the kernel, and says so in its own steps. It does **not** edit code
and does **not** ship.

## Process

1. **Gather the success criteria.** Read the plan's `## Success criteria` section, which `plan` copies
   verbatim from `clarify`'s artifact. With no plan, read the `## Success criteria` section of the
   `clarify` artifact or the brief. With neither, reconstruct the criteria from the task description
   and list them, so the verdict is checkable.
2. **Find the gate commands.** Find how *this* repo lints, type-checks, tests, builds, and audits
   across the whole repo, from its scripts, manifest or CI config. Explore the code (a sub-agent when
   the harness has one, otherwise inline) when it isn't obvious. Use the repo's actual commands;
   never substitute a generic command or invent a gate the repo doesn't define. A gate the repo
   doesn't have is N/A. Then add the plan's **Verification** commands, when its tasks name them, and
   run them **in addition** to the gates. A plan command stands in for a gate only when it runs that
   gate across the whole repo. A narrower one, such as one package or one test, never replaces it.
3. **Skip the kernel's own checks.** When the brief lists the lane checks the kernel runs after you
   complete, skip every gate whose exact command is in that list and mark it N/A with "kernel lane
   check". The kernel runs it anyway, so running it here only repeats it. A gate whose command
   differs from every listed one still runs. With no such list in the brief, run every gate.
4. **Run every remaining gate — none skippable.** Report them in this order: **lint → typecheck →
   unit tests → build → integration → e2e → security/audit → bundle-size**. That is the report
   order, not a barrier: run independent gates in parallel when the tooling allows, **never stop at
   the first failure**, and capture every gate's output so the report is complete in one pass.
   **Long runs:** run a gate that can take minutes in the background, with an explicit timeout sized
   for the machine's current load, such as Go's `-timeout` or the runner's equivalent, not the
   tool's default. Before you wait on it, tell the host how long you expect to wait when it takes
   such a report, such as agent-kernel's `progress` with `wait_minutes`. A gate its timeout killed
   is TIMEOUT, not FAIL: report the command, the limit and how far it got, so the fixer reruns it
   with more time instead of hunting a bug that may not exist.
   When the caller asks for **criteria only** (as `pr-fix` does, since its own check run covers the
   gates), skip this step and mark the gates N/A with "criteria only".
5. **Check each success criterion, goal-backward.** For each criterion, name the test, command, or
   direct observation that demonstrates it holds — and run/observe it. A criterion with no evidence is
   a FAIL, not a pass-by-assertion; "looks done" is not evidence.
6. **Render the verdict.** Wait until every run you launched has finished and you have read its
   result. The verdict is `pass` only if every gate that ran is green AND every success criterion
   has passing evidence. Otherwise it is `fail`, and a TIMEOUT gate is not green. Report, for each
   failure: the **exact command run**, its **error output**, and the **location**
   (file/line/criterion). Do not attempt fixes here, not even a one-line typo. Then fill the
   Validation section, the one place the verdict lives: `pass` or `fail`, and the failure count,
   which is the number of entries under Failures.

## Never mask a failure to go green

Disabling a test, skipping a spec, loosening a lint rule, or lowering a threshold to make a gate pass
is a hard red flag — it converts a real failure into a hidden one. If a gate fails, report it as a
FAIL with its evidence. The only legitimate skips are a gate the repo doesn't define, a kernel lane
check, and the gates in a criteria-only run, each recorded as N/A with its reason.

## Output schema (the verdict)

```markdown
# Validation: <task>
## Gates
  - <gate>: PASS | FAIL | TIMEOUT | N/A — `<exact command>`  (on FAIL: error + location; on TIMEOUT: limit + how far it got; on N/A: why)
## Success criteria
  - [x] <criterion> — evidence: <test/command/observation>
  - [ ] <criterion> — FAIL: <what's missing + where>
## Failures (for the caller to fix)
  - `<exact command>` → <error output> @ <file:line | criterion>
## Validation
  - verdict: pass | fail
  - failures: <number of entries under Failures>
```

A `pass` verdict means nothing in the Failures section. List every failure, not just the first — one
pass should give the fixer everything to act on.

Run the [report voice pass](../write-like-me/references/report-voice.md) on the verdict's prose
before you hand it back. Headings, gate names, PASS, FAIL, TIMEOUT and N/A marks, exact commands,
error output, locations and the Validation section stay byte for byte.

## Red flags

- Disabling/loosening a test, spec, lint rule, or threshold to turn a gate green.
- Rerunning a gate whose exact command is a kernel lane check in the brief.
- Marking a success criterion PASS without a test/command/observation behind it.
- Reporting only the first failure when later gates also failed — the fixer needs the whole set.
- Calling a run its timeout killed a FAIL, or rendering the verdict while a launched run is still going.
- Shipping, merging, or invoking another skill other than `write-like-me` for the report voice
  pass — `validate` returns a verdict to its caller and stops.

## Verification checklist

- [ ] Success criteria came from the plan's `## Success criteria` section (or clarify's, or were reconstructed and listed).
- [ ] Every repo gate ran across the whole repo (or was N/A with its reason), plus the plan's Verification commands.
- [ ] Every N/A gate says why: not defined by the repo, a kernel lane check, or a criteria-only run.
- [ ] No code was edited and nothing was shipped.
- [ ] The Validation section's count matches the Failures list, and the verdict is `pass` only when that list is empty.
