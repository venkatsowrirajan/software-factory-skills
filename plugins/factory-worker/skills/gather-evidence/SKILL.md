---
name: gather-evidence
description: >-
  Answer a question in a report lane with cited evidence from code, git history, logs, metrics,
  traces, dashboards and CI runs, and change no code. Use when a brief asks for a report on how
  something behaves, what changed or why a number moved. For a bug, use diagnosing-bugs.
---

# Gather evidence

A report lane runs this for a question that isn't a bug. It changes no code. Its report goes back
to the captain, who judges it with `investigate`.

## Scope

Restate the question in one sentence and say what would answer it. Take the sources and their
scope from the brief: which sources apply, the time range, the services and the environment. If
the brief leaves the scope out, pick the narrowest one that can answer the question and say which
you picked. Read [where to look](references/sources.md) and use the sources the brief names. Add
another only when the named ones can't answer, and say why.

## Gather

Start with the cheapest source that can settle a claim, often the code, and move to logs and
metrics when the code can't say what happened. Keep each query or command exactly as you ran it,
with its output. Stop when the question is answered, or when nothing left to check could change
the answer.

## Report

Write the report where the brief says. Give the answer first. Then list each claim with its
citation, marked observed or inferred, then what you couldn't check and why, and what would change
the answer. Invoke the `write-like-me` skill for the report's prose.

Run the [report voice pass](../write-like-me/references/report-voice.md) on the report and the
`complete` summary, keeping queries, commands, output and `file:line` references exact.

## Outcomes

Each word is a way this skill can end. The skill graph picks what runs after it.

- done: the report answers the question, with every claim cited and marked observed or inferred.
