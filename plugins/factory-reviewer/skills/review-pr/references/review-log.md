# Review log entry

Every review-pr report ends with exactly one review log entry. Another tool copies it into the PR
description so human reviewers see the latest review and its result. The entry describes only this
round. It replaces any earlier entry and never builds a history. Review-pr never edits the PR
itself. The full report stays where the caller keeps it.

## Format, version 1

```markdown
<!-- review-log:entry v1 -->
**Review at <short sha>:** <clean | changes requested | blocked>. Blocking <b>, should-fix <s>, nits <n>.
<earlier items in one line>
<needs-user-decision items in one line>
<!-- review-log:end -->
```

The two markers and the first line are fixed, so tools can parse the result and counts. Keep them
byte for byte apart from the values. A later change to that fixed part bumps `v1`. Everything
between the first line and the end marker is free prose.

## Filling it in

- **Short sha:** the first 7 characters of the reviewed `HEAD_SHA`.
- **Counts:** blocking is must-fix items (Critical regressions or worsened defects). Should-fix is
  Important items. Nits is Suggestions plus pre-existing issues marked fine for a follow-up PR.
- **Result:** blocked when the review could not reach a verdict, such as missing inputs, a head
  mismatch or code that could not be built or tested. Otherwise clean when blocking and should-fix
  are both 0, and changes requested when either is above 0.
- **Earlier items:** one line on the earlier findings, by core ID, saying which are fixed, partly
  fixed or not fixed. Leave the line out on a first review.
- **Needs user decision:** one line on the "Dropped, user's call" items and any open question only
  the user can settle. Leave it out when there are none.
- You may mention the round number in the prose when you know it. Never count earlier entries to
  find it.

Invoke `write-like-me` for the prose lines, since the text goes out under the user's name in the PR
description. Then scan those lines for U+2014 and `;` as in the
[postable-text checks](postable-text.md). The voice pass must not change the fixed first line.

## Rules

- The whole entry, markers included, stays under 10 lines. No per-finding list. Findings, evidence
  and method stay in the full report.
- The entry is the last thing in the report. Nothing follows `<!-- review-log:end -->`.
- Plain markdown only. No HTML beyond the two markers, no collapsible sections, no tables.
- No secrets or tokens, no local paths outside the repo (scratch clones, `$TMPDIR`, home
  directories), and no worker-internal instructions, lane details or prompts. File paths are
  repo-relative.
- Exactly one entry per report.
