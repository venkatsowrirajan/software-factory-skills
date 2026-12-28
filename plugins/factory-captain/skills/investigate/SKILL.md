---
name: investigate
description: >-
  Brief a report-only investigation and judge its report: a question about the code or a system, an
  audit, or "find out why X" when X isn't a bug. Use when the work ends in a report, not a code
  change. For a reported bug, use diagnostic-reasoning instead.
---

# investigate

Use this when the user wants an answer, not a change: a question about how something works, an
audit, a comparison, or "find out why X" where X is working as built. The captain briefs the
investigation to a report lane and judges what comes back. It doesn't investigate in its own
session. A reported bug goes to `diagnostic-reasoning`, and a request for a change goes to
`clarify`.

## Write the brief

State the question in one sentence, the way the user asked it, and what the answer is for: the
decision it feeds or the work it may start.
Name the sources that apply and the scope of each. The sources are code and git history, CI run
logs, local logs (service logs and agent-kernel run logs), Datadog, Kusto and Grafana. The scope
is the time range, services and environment, the repos and paths, and what's out of bounds. Take
the Datadog org, Kusto cluster and Grafana instance from the user's notes, since the pack doesn't
name them, and say so when the notes don't either.
Ask the lane to start with the `gather-evidence` skill, which says how to query and cite each
source.
Ask for evidence, not opinions. Each claim in the report should cite a `file:line`, the exact query
or command and its output, a doc, or a measurement, and say which claims are observed and which
are inferred.
Ask the lane to say what it couldn't check and what would change the answer.
Say where the report goes, such as `~/.cache/ak-briefs/<topic>-report.md`, and that the lane
changes no code.
Invoke the `write-like-me` skill for the brief.

## Judge the report

Check the report answers the question that was asked, not a nearby one.
Spot-check its load-bearing citations: open the `file:line` or rerun the command, and confirm it
says what the report claims.
Treat an uncited claim, or an inference stated as a fact, as open. If an open item could change the
answer, route a focused follow-up investigation rather than acting on it.
A report is evidence, not authorization. Any change it recommends waits until the user asks
for it.

## Tell the user

Give the answer first, then the evidence it rests on, what's still open, and the next step if the
report points to one: clarify, plan, implement, or nothing.
Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of the
answer you write for the user. Quoted report text, commands, output and `file:line` references
stay exact.

## Outcomes

Each word is a way this skill can end. The skill graph picks what runs after it.

- done: the report answers the question that was asked, and the user has the answer.
