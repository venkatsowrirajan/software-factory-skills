# The skill graph by use case

[`registry.json`](../registry.json) declares which skill a piece of work starts at and which skills may follow. [The registry](registry.md#skill-graph) explains the fields. This page draws the graph one kind of work at a time.

How to read the drawings:

- A blue pill is a trigger, one of the words in an entry's `on`. It names the kind of work that starts the flow at that skill.
- A white box is a skill run as a move. A solid arrow is a `next` move, labeled with what it carries, or with the outcome when it isn't `done`. `user's yes` on an arrow marks a guarded move, one the captain makes only when the user says so.
- A grey box with a dashed arrow is a `calls` step: a skill that runs inside the move above it and returns to it. Calls mean "may call", so a bug fix runs the `diagnosing-bugs` sibling sweep but a feature doesn't.
- A yellow box is a lens, an optional pass that runs only when the brief asks for it.
- `end` closes the flow. `user` hands the decision back to the user.

Every skill that writes prose also calls `write-like-me`. The drawings leave it out to stay readable.

## Vague feature request

![clarify, then plan, then implement, then review](skill-graph/feature-request.svg)

The work starts at `clarify`, which turns the request into requirements. `plan` turns those into a plan, `implement` builds it, calling `simplify` and `validate` before it reports, and `review` checks the diff. When a design decision is still open, `clarify` ends on `open` and goes to `grill-me`, and when only the user can answer, it ends on `ask_user`. It never skips `plan` to go straight to `implement`. A change that's already clear starts at `implement` instead. `plan` has the same way out on `open`, and when a requirement turns out missing or untestable it ends on `gap` and goes back to `clarify`.

## Small clear change

![implement, then review](skill-graph/clear-change.svg)

When the change is already clear, it skips the captain skills and starts at `implement`.

## Multi-PR change

![plan splits into to-tickets, then implement per ticket](skill-graph/multi-pr.svg)

When `plan` finds the work spans several PRs, its `split` outcome goes to `to-tickets`. Each ticket then runs as its own `implement` flow.

## Bug

![bug enters at diagnostic-reasoning, red main enters at diagnosing-bugs](skill-graph/bug.svg)

A reported bug starts at `diagnostic-reasoning`, where the captain briefs the investigation and judges its report. The report goes to the user, since a diagnosis isn't permission to change code. `implement` fixes the bug only with the user's yes, or `plan` first when the fix is too big for one slice. When the report leaves a question open, `diagnostic-reasoning` ends on `gap` and routes a follow-up investigation to `diagnosing-bugs`. A flaky test or red CI on the main branch starts at `diagnosing-bugs`, which finds the root cause and hands its report to `diagnostic-reasoning`. The fix in `implement` runs the `diagnosing-bugs` sibling sweep as a call.

## Stress-test an idea

![grill-me, then plan, clarify or end](skill-graph/idea.svg)

`grill-me` interviews the user about a plan or idea. Once the user confirms the shared understanding, the next step is `plan`. When the decisions are made but the success criteria aren't measurable yet, it ends on `gap` and goes back to `clarify` with the user's yes. It ends when the idea doesn't hold up.

## PR with CI failures, review comments or conflicts

![pr-fix and review loop, capped at four rounds](skill-graph/pr-follow.svg)

A follow round on a delivered PR starts at `pr-fix`, whatever brought it back: a failing check, a conflict with the base or new review comments. `pr-fix` calls `diagnosing-bugs` for a failure it has to trace, `simplify` on just that round's diff, and `validate` on the criteria.

The registry's `graph.limit` caps every loop move at four rounds, and the `changes` move from `review` back to `pr-fix` is one of them. Before the PR is open, the same verdict goes back to `implement` instead. After four rounds the captain stops and asks the user to ship anyway, run more rounds, or fail the work. A review whose verdict is `ask_user` also goes to the user. Today agent-kernel caps review rounds with its own `review_rounds` setting, which also defaults to 4, and reading the limit from the registry instead is a follow-up on the kernel side.

## Reviewing someone else's PR

![review-pr calls review-core, which calls review-intent, and the simplification lens when requested, which runs simplify in suggest-only mode](skill-graph/review-pr.svg)

`review-pr` drafts a review for the user to post. It runs the shared `review-core` method, which always runs `review-intent`. When the captain asks for simplification ideas, `review-core` also runs its simplification lens, which runs `simplify` in suggest-only mode and reports what it lists as nits. That mode never edits or commits, so the simplify rules live in one place and the review stays read-only. The review role carries `simplify` for this, and `validate` because `simplify` calls it. The lens is unmeasured until the reviewer skills have an eval suite.

## Cleanup or refactor only

![simplify, then review](skill-graph/cleanup.svg)

Work that only tidies code starts at `simplify`. With no caller to finish the job, it commits its own refactor commits, calls `validate`, and reports. Its diff then goes to `review`.

## Investigation with no code change

![investigate briefs gather-evidence, which hands its report back, then end, clarify, plan or implement](skill-graph/investigation.svg)

A question, an audit, or "find out why X" when X isn't a bug starts at `investigate`. The captain briefs a report lane, naming the sources that apply and their scope. The lane runs `gather-evidence`, which reads the shared [where to look](../plugins/factory-worker/skills/gather-evidence/references/sources.md) guide for code, git history, CI, local logs, Datadog, Kusto and Grafana, and hands its report back to `investigate` to judge. `diagnosing-bugs` reads the same guide. Most investigations end there. When the answer calls for work, it carries the report to `clarify`, `plan` or `implement`, and all three moves are guarded: the captain takes one only when the user asks for it.

## An off-graph move

![the captain asks the user before a move the graph doesn't have](skill-graph/off-graph.svg)

The graph doesn't stop a move it doesn't list, and the kernel never refuses one. Before the captain makes such a move, say sending a review back to `clarify`, it asks the user. When the user keeps approving the same move, the graph is missing that edge, so add it to `registry.json`.
