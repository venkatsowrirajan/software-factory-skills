# Where to look

Code isn't the only evidence. This page says when to use each source and how to scope it. It names
no Datadog org, Kusto cluster or Grafana instance. Those come from the user's notes, through the
brief or the lane's memory. If neither names the one you need, say so and ask before you guess.

## Rules for every source

- Scope each query before you run it: a time range with absolute timestamps and a timezone, the
  service and the environment. Start narrow and widen only when the narrow query comes back empty.
- Each claim cites the exact query or command you ran and the output it rests on, trimmed to the
  lines that matter. A claim with no query behind it is inferred, so mark it inferred.
- Redact secrets, tokens and personal data in anything you quote. Write `<REDACTED>` in their place.
- Only read. Don't mute a monitor, edit a dashboard, rerun a CI job or write to any system.
- When a source isn't reachable in this session, because there's no tool or no access, say so in
  the report and go on with the others. Never fill the gap from memory.

## Datadog

Use it for how a deployed service behaves: error rates, latency, traffic, one request's trace, or
whether a monitor fired. Use the session's Datadog MCP tools for logs, metrics, traces, monitors
and dashboards. Scope with the `service` and `env` tags and an explicit from and to. Cite the query
string, the time range and the values or counts it returned. For a dashboard, cite the widget's
query, not the picture.

## Kusto (KQL)

Use it for telemetry and event tables. Use whatever Kusto tool the session has. If it has none, say
so in the report and don't guess at results. Open each query with a `where` on the time column,
like `Timestamp between (datetime(2026-12-01T00:00Z) .. datetime(2026-12-02T00:00Z))`, then the
service and environment columns. `summarize` or `take` before you pull raw rows. Cite the cluster
and database as the notes name them, the full query and the rows it returned.

## Grafana

Use it when the team's view of a metric lives on a dashboard. Open the panel's query (PromQL, LogQL
or SQL) and read or run it with the time range and dashboard variables set explicitly. Cite the
dashboard, the panel title, the query with its variables filled in, the time range and the values.
The rendered graph on its own isn't evidence.

## Local logs

Use them for what a service on this machine, or an agent-kernel lane, did. Service logs live where
the service writes them. agent-kernel keeps each lane's runs under `$AK_HOME/runs/<lane>/`, where
`AK_HOME` defaults to `.agent-kernel` in your home dir. Each run has its own numbered dir, with
files such as `prompt.md` and `checks.log`. Search the narrowest dir with `rg`, never all of home.
Cite the path, the command and the matching lines with their timestamps.

## CI run logs

Use them for what a check did on a given commit. Find the run by commit SHA and workflow, then read
the job's log, for example with `gh run view <run-id> --log-failed`. Cite the run ID or URL, the
commit SHA, the job and the log lines.

## Code and git history

Use them for how something is built and when it changed: `rg`, `git log -S`, `git log -L` and
`git blame`. Cite `file:line` at a named commit, and the commit SHA for every claim about history.
