# Voice pass on reports

Every review-pr and review report gets a voice pass on all of its prose. That covers the report
file, the lane's summary for summary-only briefs, kernel verdict text and the standalone report
for the author. Postable drafts get the stricter [final pass](postable-text.md) instead.

Freeze the facts first: finding IDs and order, severity, confidence, classification, path, side,
line, test results and counts. Then invoke the `write-like-me` skill on the prose: the summary and
overall take, each finding's description, evidence and fix, earlier-finding status, the reasons
under "Dropped, user's call", commands-run notes and limitations. Use the status update register.
If the name is ambiguous, use any listed copy. They are identical.

The voice changes wording only. Keep these exactly as they are:

- Code, identifiers, commands, `file:line` references, SHAs, paths and command output.
- Text quoted from a reviewer, the PR or its author.
- Required headings and table columns.
- Machine-read markers and fixed lines, such as the [review log entry](review-log.md)'s markers and
  first line, Final counts lines and the brief's verdict fields and values.

After the pass, compare the frozen facts with the rewritten report and restore any that changed.
If the voice skill is unavailable, say so in the limitations and don't claim the report sounds like
the user.
