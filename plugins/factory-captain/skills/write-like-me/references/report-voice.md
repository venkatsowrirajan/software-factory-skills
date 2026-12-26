# Voice pass on reports

Every report a listed skill writes gets this voice pass on its prose. A listed skill is one that
links this file from the step that writes its report. That covers reports for a worker, the
kernel, the captain or the user, such as a validation verdict, a diagnosis, a summary of what was
built, a review report, a lane's `complete` summary and a voice profile build report.
The pass changes wording only. Everything a reader or a parser relies on stays byte for byte.

Per VISION.md, this pass is unmeasured until the voice skill has an eval suite.

## Skip

The pass skips text that already passed its own voice pass and checks, and leaves it as it is:

- Postable drafts embedded in the report, such as comment bodies, replies, PR descriptions and
  commit messages.
- A review log entry, markers, first line and prose lines alike.

## Freeze

Before the pass, record the facts: the verdict, IDs and their order, severity, confidence, counts,
test results and every pass, fail or N/A mark. Also record, byte for byte, every code span, fenced
block, quoted passage and heading in the report. Then record these wherever they appear, inside
backticks or not: identifiers, commands, SHAs, paths, `file:line` references, URLs, command and
error output, template lines, table columns, the brief's verdict field names and enum values, a
skill's verdict line and the brief's Final counts section.

## Rewrite

Invoke the `write-like-me` skill on the prose only, in the status update register unless the
linking step names another. If the name is ambiguous, use any listed copy. They are identical.

The voice changes wording only. Keep these exactly as they are:

- Code, identifiers, commands, `file:line` references, SHAs, paths and URLs.
- Command output and other error output, such as CI logs, stack traces and test failure text.
- Quoted text from a reviewer, the PR or its author, and text from a worker, subagent, the kernel
  or a tool that the report quotes as data.
- Required headings, template lines and table columns.
- Machine-read markers and fixed lines, such as the brief's Final counts section, the brief's
  verdict field names and enum values, and a skill's verdict line.

## Check

After the pass, compare the rewritten report with everything frozen. Compare every code span,
fenced block, quoted passage, heading, identifier, command, SHA, path, `file:line` reference, URL,
piece of command or error output, template line, table column, verdict field name and value,
verdict line and the Final counts section byte for byte with the frozen copy. Then compare the
frozen facts: the verdict, IDs and their order, severity, confidence, counts, test results and
every pass, fail or N/A mark must match. Restore anything that changed and rewrite only the
wording around it.

If the voice skill can't be invoked, say so in the report and don't claim the report sounds like
the user. That note is about wording, so on its own it doesn't change the report's verdict. A
skill that runs other checks with the voice skill's word list says what a missing list blocks.
