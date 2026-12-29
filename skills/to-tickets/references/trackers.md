# Filing tickets in a tracker

Read this in step 5, after the local files are written and the user chose a tracker for this run or
as a standing choice. It never widens that choice. Detect only the chosen tracker, and don't write
anything to a tracker when you're only saying you could file there.

## Detect

- **GitHub.** Use `gh-axi` when it's on PATH, otherwise `gh`. `gh auth status` must pass, and
  `gh repo view --json nameWithOwner,hasIssuesEnabled` must show the repo with issues enabled.
- **Linear.** The session must have Linear MCP tools. Ask for the team if the user didn't name it.
- **Jira.** The session must have Jira MCP tools. Ask for the project key and the issue type if the
  user didn't name them.

The Linear and Jira tool names depend on which MCP server the user installed, and we haven't checked
them against a real server. Find the tools by name in the session, and read each tool's schema
before you call it. Don't guess a tool name or a field.

If the chosen tracker fails any of these checks, stop and say what's missing. Don't file in another
tracker.

## Body

The issue title is the ticket title. The body is the ticket file without its heading and its
**Tracker** and **Lane** lines. In "Blocked by", use the blockers' real ids, such as `#12` on
GitHub. End the body with this marker on its own line:

```text
to-tickets: <feature-slug>/<NN>
```

## Blocking edges

File in `NN` order, so each blocker already has an id when the ticket that waits on it is filed.

- **GitHub.** Always keep a `Blocked by #N` line in the body, and add GitHub's own dependency too.
  - `gh-axi issue create --blocked-by <number>` sets it on create, and
    `gh-axi issue edit <number> --add-blocked-by <number>` adds it later.
    `gh-axi issue view <number> --fields blockedBy,blocking` reads it back.
  - Plain `gh` has no blocked-by flag. Use the REST call:

    ```sh
    gh api -X POST repos/{owner}/{repo}/issues/<number>/dependencies/blocked_by -F issue_id=<id>
    ```

    `<number>` is the blocked issue's number. `issue_id` is the blocking issue's numeric `id`,
    not its number. Read it with `gh api repos/{owner}/{repo}/issues/<number> --jq .id`.
  - Make a parent issue with the tickets as sub-issues only when the user asks for one. Sub-issues
    mean parent and child, not blocking. Use `gh-axi issue subissue add <parent> <child>...`, or
    `POST repos/{owner}/{repo}/issues/{issue_number}/sub_issues` with the child's numeric `id` as
    `sub_issue_id`.
- **Linear.** Add a "blocks" relation from the blocker to the blocked issue, if the MCP tools offer
  one.
- **Jira.** Add an issue link of type "Blocks" from the blocker to the blocked issue, if the MCP
  tools offer one and the project has that link type.

If the tracker's tools can't link issues, keep the blockers as text in the body and tell the user
which links are missing.

## Reruns

- A ticket whose **Tracker** line has an id is already filed. Update that issue if the ticket
  changed, and never file it again.
- Before filing a ticket with no id, search the tracker for its marker. On GitHub use
  `gh issue list --state all --search '"to-tickets: <feature-slug>/<NN>" in:body'`. Search ignores
  punctuation, so record a hit's id only when its body has the exact marker line, and then treat
  the ticket as filed. Search also lags just after an issue is created, so a ticket filed seconds
  ago may not show up yet. That's why the id goes to the **Tracker** line right away.
- Write the id to the **Tracker** line as soon as the issue exists, before you file the next one.
- Never close, delete or reopen an issue.

## Partial failure

Stop at the first create or link that fails. Don't roll back what you filed. Report three lists:

- **Filed:** each ticket with its id, and any links that are missing.
- **Failed:** the ticket and the error.
- **Not tried:** the tickets after it.

A rerun resumes at the first ticket with no id, and adds any missing links.
