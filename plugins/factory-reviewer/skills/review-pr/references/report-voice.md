# Voice pass on reports

Every review-pr and review report gets a voice pass on its prose. That covers the report file, the
lane's summary for summary-only briefs, kernel verdict text and the standalone report for the
author. Postable drafts get the stricter [final pass](postable-text.md) instead.

## Order

1. Write the report body and freeze it as described below.
2. Run this pass on the body.
3. Build the [review log entry](review-log.md) and append it. It gets its own voice pass and checks
   there, so this pass skips the whole entry, markers, first line and prose lines alike.
4. Then update the ledger: standalone ledger files, or the local updates a lane returns.

## Freeze

Before the pass, record the facts: finding IDs and order, severity, confidence, classification,
path, side, line, test results and counts. Also record, byte for byte, every code span, fenced
block, quoted passage and heading in the body.

## Rewrite

Invoke the `write-like-me` skill on the prose: the summary and overall take, each finding's
description, evidence and fix, earlier-finding status, the reasons under "Dropped, user's call",
commands-run notes and limitations. Use the status update register. If the name is ambiguous, use
any listed copy. They are identical.

The voice changes wording only. Keep these exactly as they are:

- Code, identifiers, commands, `file:line` references, SHAs and paths.
- Command output and other error output, such as CI logs, stack traces and test failure text.
- Quoted text from a reviewer, the PR or its author, and text from a worker, subagent, the kernel
  or a tool that the report quotes as data.
- Required headings and table columns.
- Machine-read markers and fixed lines, such as the brief's Final counts section and the brief's
  verdict fields and values.

## Check

After the pass, compare the frozen facts with the rewritten body. Compare every code span, fenced
block, quoted passage and heading byte for byte with the frozen copy. Restore anything that changed
and rewrite only the wording around it. If the voice skill is unavailable, say so in the limitations
and don't claim the report sounds like the user.
