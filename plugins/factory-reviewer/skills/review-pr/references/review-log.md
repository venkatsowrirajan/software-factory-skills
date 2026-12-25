# Review log entry

Every review-pr report ends with exactly one review log entry. Another tool copies it verbatim into
the PR description so human reviewers see every round and its result. Review-pr never edits the PR
itself. The full report stays where the caller keeps it. The entry is only the summary.

## Format, version 1

```markdown
<!-- review-log:entry v1 -->
### Round <N> at <short sha> (<YYYY-MM-DD>)
**Result:** <clean | changes requested | blocked>
**Counts:** blocking <b>, should-fix <s>, nits <n>, needs user decision <d>
**Method:** review-pr (<depth>); independent sub-agent: <yes | no>; tests run: <one line>; fault injection: <one line or none>
**Earlier items:** <id> <FIXED | PARTLY | NOT FIXED>, ... (or none)
**Findings:**
- <id> (<severity>) <one-line summary> (<file:line>)
**Needs user decision:** <one line each, or none>
<!-- review-log:end -->
```

Keep the two marker comments, the heading and the bold labels byte for byte. A later format change
bumps `v1`, so tools can tell versions apart.

## Filling it in

- **Round:** count the `<!-- review-log:entry` markers already in the PR body supplied with the
  review context and add one. With no PR body or no entries, use 1.
- **Short sha:** the first 7 characters of the reviewed `HEAD_SHA`. **Date:** the UTC date the round
  ran.
- **Counts:** blocking is must-fix items (Critical regressions or worsened defects). Should-fix is
  Important items. Nits is Suggestions plus pre-existing issues marked fine for a follow-up PR.
  Needs user decision is the "Dropped, user's call" items and any open question only the user can
  settle.
- **Result:** blocked when the review could not reach a verdict, such as missing inputs, a head
  mismatch or code that could not be built or tested. Otherwise clean when blocking and should-fix
  are both 0, and changes requested when either is above 0.
- **Method:** the testing depth (thorough or light), whether core's roles ran in fresh sub-agents,
  the test commands or suites in one line, and the fault injection run in one line or `none`.
- **Earlier items:** every unresolved finding from earlier rounds with its core ID and status. Write
  `none` on the first round.
- **Findings:** one line per finding with its core ID, severity, a one-line summary and its
  `file:line`. Write `- none` when there are none. Evidence and fixes stay in the full report.
- **Needs user decision:** one line per item, or `none`.

## Rules

- The entry is the last thing in the report. Nothing follows `<!-- review-log:end -->`.
- Plain markdown only. No HTML beyond the two markers, no collapsible sections, no tables.
- No secrets or tokens, no local paths outside the repo (scratch clones, `$TMPDIR`, home
  directories), and no worker-internal instructions, lane details or prompts. File paths are
  repo-relative.
- Exactly one entry per report.
