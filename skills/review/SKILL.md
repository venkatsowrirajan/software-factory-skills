---
name: review
description: Review a local code change for its author before delivery. Produce a terse local report for the author or an internal kernel review verdict, with no posting.
---

# Review your own change

Read `../review-core/SKILL.md` and its references, then run that method. This wrapper owns only the
author-facing report and kernel verdict. Someone else's PR belongs to `review-pr`.

## Scope and rounds

Use the fixed checkout and PR context from the brief. Do not fetch PR context yourself. No push,
posting, GitHub approval or forge changes. If asked for `--comment`, write local drafts only.
Drop pre-existing findings from the author-facing findings and verdict, retain testing limitations.
Keep verified regressions and worsened defects.

Review until clean: after the author or `pr-fix` commits fixes, pin the new head, verify each earlier
finding against code and review the full `MERGE_BASE..HEAD_SHA` diff again. Do not edit the
author's code yourself.
Return actionable findings to the fix round, do not loop on an unchanged head. An unresolved
disagreement at the graph's round cap is an open question, not a clean result.

Honor the depth the caller asks for. A kernel review lane's brief asks for **thorough**, so run
thorough there. A caller that names no depth gets **light** adversarial testing, and
**thorough** only when it identifies the final pre-merge round. No personal persistent ledger in
a lane.

## Verdict

Every committed-scope review ends in the typed verdict that `../review-core/references/verdict.md`
defines, after the human-readable report. Its rule applies as written: any `blocking`,
`should_fix` or `ask_user` finding makes it `request_changes`, and unreviewed paths and limitations
are marked `should_fix` findings. Report regressions and worsened defects, and the ask-user findings
from review-intent. Pre-existing findings stay out, as above. Fill `head_sha`, `base_sha`, `intent`,
`risk`, `coverage`, each finding's `confidence` and the verdict summary from review-core's output,
and run that reference's checks before emitting it.

## Kernel review lane

The brief's output contract overrides standalone Markdown and advisory role wording. The parent
validates impact before it assigns the final severity. Build the verdict first, then finish
through the brief's verdict tool. `approve` takes only a `summary`: the report, opening with the
verdict summary, listing its nits and ending in the verdict block. `request_changes` takes only
`findings`, in one of two forms. The brief's `request_changes` line says which: with severities, it
asks for a severity on each finding.

| Brief | `request_changes` takes `findings` as | What the worker gets |
|---|---|---|
| With severities | a list, each verdict finding's `severity`, `where` and `text` | `blocking` as required fixes, the rest as optional |
| Without severities, the default | one text, each finding's `file:line`, what is wrong and why | every finding as a required fix |

With severities, call `request_changes` exactly when the verdict has a `blocking`, `should_fix` or
`ask_user` finding, and `approve` otherwise. The tool takes only `blocking`, `should_fix` and `nit`,
so pass an `ask_user` finding as a `should_fix` whose `text` starts with `ask_user: `.

Without severities, call `request_changes` exactly when the verdict has a `blocking` or
`should_fix` finding, and put only those in its text, each one's severity first. Leave `ask_user`
and limitation findings out of it, since the worker would take them as required fixes. When the
verdict has an `ask_user` finding and nothing the author must fix, call `approve` and list the
ask-user questions in its summary under **Needs user decision**. A limitation means the review
didn't finish, so report it through `blocked`, never `approve`.

Don't add `confidence`, `schema` or any other field to either tool call. The worker must leave an
`ask_user: ` item alone: the user answers it, and it never goes back as a required fix. Missing
inputs or verdict tools go through the brief's reporting mechanism, such as `blocked`, never a
clean approval.

## Standalone report

Emit a terse local report for the author or `pr-fix`, grouped `blocking`, `should_fix`, `nit` and
Ask user, in that order. The Ask user group is for the user, not for the author or `pr-fix` to fix.
Each item has its ID, confidence, `file:line`, evidence and concrete fix, or for Ask user the
question. Keep Standards and Spec distinct. Include strengths and test limitations. Even when clean,
emit the summary and say no findings were found. In committed scope, end with the verdict summary
and the verdict block. Requested comment drafts go to a local file with path, side, line and body,
using core severity prefixes and validated diff anchors, never to GitHub.

## Voice

This applies to both the kernel review lane and the standalone report. Run the
[report voice pass](../review-pr/references/report-voice.md) on the prose of every report and
kernel verdict, findings and summary included, before it goes to the author or the kernel. For
text explicitly intended to go out under the user's name, such as a reply on their PR thread or a
PR description, apply the final-pass contract in `../review-pr/references/postable-text.md`. Both
change wording only, not the findings.

## Outcomes

Each word is a way this skill can end. The skill graph picks what runs after it.

- approve: the verdict is `approve`, with no `blocking`, `should_fix` or `ask_user` finding.
- changes: the verdict holds a `blocking` or `should_fix` finding the author has to fix.
- ask_user: the verdict holds an `ask_user` finding, which the user answers.
