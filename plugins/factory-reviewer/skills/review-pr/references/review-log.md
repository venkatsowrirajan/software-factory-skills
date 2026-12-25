# Review log entry

Every review-pr report ends with exactly one review log entry. Another tool copies it into the PR
description so human reviewers see the latest review and its result. The entry describes only this
round. It replaces any earlier entry and never builds a history. Review-pr never edits the PR
itself. The full report stays where the caller keeps it.

The entry is for the descriptions of PRs the kernel manages, which the user can edit. For a PR by
another author, such as an open source contribution, the entry stays in the report. No tool copies
it into a PR the kernel doesn't manage. The user can paste it there themselves after approving that
exact text. The HTML comment markers are parse markers for that copy, not attribution, so they
don't break review-pr's rule against markers in postable text.

Per VISION.md, this format is unmeasured until review-pr has an eval suite.

## Format, version 1

```markdown
<!-- review-log:entry v1 -->
**Review at <sha>:** <result>. Blocking <b>, should-fix <s>, nits <n>.
<earlier items in one line>
<needs-user-decision items in one line>
<!-- review-log:end -->
```

For example:

```markdown
<!-- review-log:entry v1 -->
**Review at 3f9c2ab:** changes requested. Blocking 1, should-fix 0, nits 2.
F2 is fixed now, but F1 still drops the error on the retry path.
<!-- review-log:end -->
```

The two markers and the first line are fixed, so tools can parse the result and counts. A later
change to that fixed part bumps `v1`. Everything between the first line and the end marker is free
prose. The first line follows this grammar exactly:

- `<sha>` is the first 7 lowercase hex characters of the commit that was checked out and reviewed.
- `<result>` is one of `clean`, `changes requested` or `incomplete`.
- `<b>`, `<s>` and `<n>` are digits only, with no words, signs or ranges.

## Filling it in

- **Counts:** cover every finding open at this head, both new ones and earlier ones with ledger
  status `open` or `partially-addressed`. Count regressions and worsened defects by severity:
  Critical is blocking, Important is should-fix and Suggestion is a nit. Every pre-existing item
  counts as a nit, and only as a nit.
- **Result:** `incomplete` when the review could not reach a verdict: missing inputs, a head
  mismatch, code that could not be built or tested, or required checks that did not run. It still
  prints counts, the ones found so far or 0. `clean` needs all of: blocking 0, should-fix 0, no
  review limitation and no open needs-user-decision item. Anything else, including limitations
  that don't make the review `incomplete`, is `changes requested`. This value is a summary word,
  not GitHub's `CHANGES_REQUESTED` review state.
- **Reason:** whenever the result isn't `clean` and all counts are 0, add one prose line giving the
  reason, such as the limitation or the open question.
- **Closed or merged PR:** print `incomplete` with counts of 0 at the snapshot's head, and say in
  the prose that the PR was closed or merged so no review ran.
- **Earlier items:** one line on the earlier findings, by core ID, saying which are fixed, partly
  fixed or not fixed. Leave the line out on a first review.
- **Needs user decision:** one line on open questions only the user can settle. Every open
  `ask_user` finding in the verdict block is one of these, so `clean` holds exactly when the block's
  verdict is `approve`. Among open questions, only these keep `clean` from applying. "Dropped,
  user's call" items stay in the report and are not summarized here. Leave the line out when there
  are none.
- You may mention the round number in the prose when you know it. Never count earlier entries to
  find it.

Invoke `write-like-me` for the prose lines, since the text goes out under the user's name in the PR
description. If the name is ambiguous, use any listed copy. They are identical. The voice pass must
not change the fixed first line. Then run [postable-text check 2](postable-text.md) on the prose
lines, including the banned-word list from the voice skill, and fail on any match.

### Path and token scan

Also scan the prose lines for local paths and token prefixes. Bind `PROSE` to the prose lines and
run this check. It fails when `PROSE` is unset or empty. It prints each match and fails on any,
including the literal values of `$HOME` and `$TMPDIR` when they are set:

```bash
(
  : "${PROSE:?bind PROSE to the prose lines}"
  if printf '%s\n' "$PROSE" | grep -nE '(^|[^A-Za-z0-9])(sk-|gh[pousr]_|github_pat_|AKIA|ASIA|xox[abprs]-|glpat-)|(^|[^A-Za-z0-9_./-])(/Users/|/home/|/root/|/var/folders/|/var/tmp/|/private/)|(^|[^A-Za-z0-9_-])/tmp([^A-Za-z0-9_-]|$)|~/|\$\{?HOME|\$\{?TMPDIR'; then
    exit 1
  fi
  for v in "${HOME:-}" "${TMPDIR:-}"; do
    if [ "${#v}" -gt 1 ] && printf '%s\n' "$PROSE" | grep -nF -- "$v"; then
      exit 1
    fi
  done
)
```

## Rules

- The whole entry, markers included, stays under 10 lines. No per-finding list. Findings, evidence
  and method stay in the full report.
- The entry is the last start and end marker pair in the report, and the end marker is the last
  non-blank line. Never write the literal markers unescaped outside the entry. Quoted evidence may
  hold them escaped, for example in a code span with the `<!--` broken up. Parsers take the last
  pair.
- Plain markdown only. No HTML beyond the two markers, no collapsible sections, no tables.
- No secrets or tokens, no local paths outside the repo (scratch clones, `$TMPDIR`, home
  directories), and no worker-internal instructions, lane details or prompts. File paths are
  repo-relative.
- Exactly one entry per report.
