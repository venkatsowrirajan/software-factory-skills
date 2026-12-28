---
name: to-tickets
description: Break a plan, spec, or the current conversation into tracer-bullet tickets, each declaring its blocking edges, when the work needs more than one PR or lane. Use after `plan` when its Build Sequence spans several PRs, or when the user asks for tickets or issues. Writes one local file per ticket, and files them in an issue tracker only when the user chose one.
---

# To Tickets

Split a plan, spec or conversation into tickets that someone can pick up and build one at a time.
Each ticket is a tracer bullet: a thin slice that works end to end. Each one lists the tickets that
block it. This skill runs after `plan`, when the work needs more than one PR or lane. It writes local
files, and files the tickets in an issue tracker only when the user chose one. It does not build
anything, and it starts lanes only when the user asks.

## Process

### 1. Gather context

Work from what is already in the conversation. If the user passes a reference (a spec path, an issue
number or a URL), read it in full, including any comments.

### 2. Read the code

If you haven't looked at the code yet, do it now. Name things in tickets the way the code and docs
already name them, and follow the decisions the repo's docs record for the area you're touching.

If a small refactor would make the work simpler, make it the first ticket.

### 3. Draft the slices

Each slice should:

- Cut a narrow but complete path through every layer it needs (schema, API, UI, tests). Don't slice
  one layer at a time.
- Be demoable or verifiable on its own once it's done.
- Fit in one fresh context window.
- Land as one PR of about 1,000 changed lines or less, including tests. That limit is a rule of thumb
  that keeps PRs small and easy to review. A cohesive change that runs somewhat over is fine. Split
  only where there is a natural seam.

Give each ticket its blocking edges: the tickets that must be done before it can start. A ticket with
no blockers can start right away.

#### Wide refactors

Some changes are one mechanical edit that touches the whole codebase, like renaming a column or
changing a shared type. No vertical slice of that can land green. Split it in three steps instead:

1. Expand: add the new form next to the old one, so nothing breaks.
2. Migrate: move callers to the new form in batches, such as one package or directory per ticket.
   Each batch is blocked by the expand ticket. CI stays green because the old form still exists.
3. Contract: delete the old form once no caller uses it. This ticket is blocked by every migrate
   batch.

If the batches can't stay green on their own, keep the same order but put them on one shared branch.
Add a final ticket that integrates and verifies them, blocked by every batch. Only that ticket has to
be green.

### 4. Check the breakdown with the user

Show the proposed tickets as a numbered list. For each one, give:

- **Title:** a short name.
- **Blocked by:** the tickets that must finish first, if any.
- **Delivers:** the end-to-end behavior this ticket makes work.

Then ask whether the size feels right, whether each blocking edge is real, and whether any tickets
should be merged or split. Revise until the user approves.

### 5. Write the tickets

Invoke the `write-like-me` skill for each ticket's prose. If the name is ambiguous, use any listed
copy. They are identical.

Always write the approved tickets locally first, one file per ticket under
`.scratch/<feature-slug>/issues/<NN>-<slug>.md`, numbered from `01` in dependency order (blockers
first). Each file's "Blocked by" lists the numbers and titles it depends on. Use the template below:
one ticket per file, never a single combined file. These files are the record that filing, handoff
and reruns work from.

Then decide where the tickets go. Take the first of these that applies:

1. **A tracker the user named for this run**, such as "put these in Linear".
2. **A standing choice the user stated**, such as a memory note that says "file tickets for repo X
   in Linear team ENG".
3. **Local files only.** Stop here.

A GitHub remote, a logged-in `gh` or an installed Linear or Jira MCP server is never a choice on its
own. If you see one but the user chose nothing, say in one line that you could file the tickets
there, and stop. If the chosen tracker isn't available, stop and say what's missing, such as a `gh`
login, the MCP tools, or the team or project. Never switch to another tracker.

To file, follow [the tracker guide](references/trackers.md). In short:

- File in `NN` order, so every "Blocked by" names a real id. Link the blocking edges the way the
  tracker does, and fall back to body text where it can't, saying so.
- Record each ticket's id in its **Tracker** line as soon as it's filed. Before filing a ticket
  with no id, search the tracker for its marker. Never close, delete or reopen an issue.
- On a failure, stop and don't roll back. Report what was filed, what failed and what wasn't
  tried. A rerun picks up at the first ticket with no id.

### 6. Hand the tickets to agent-kernel

Do this only when the user asks agent-kernel to build the tickets. Each ticket is one lane. Pass
the ticket file's text as the lane's task, not its path: `.scratch/` is untracked, so the lane's
worktree doesn't have it.

- Call `submit_task` once for each ticket with no open blocker.
- For each blocked ticket, call `add_todo` with text that names the ticket file: its path and a
  one-line title. Todo text is capped at 1000 bytes, so never paste the ticket itself. Set
  `blocker` to the blocking ticket's lane id when there is exactly one blocker and it already has a
  lane. Otherwise name the blocking tickets in free text. A free-text blocker never turns ready on
  its own, so check those todos by hand.
- Re-check a free-text todo when one of its blockers gets a lane or merges. If exactly one open
  blocker is left and it has a lane, such as 03 waiting on 02 in a chain 01, 02, 03, call
  `done_todo` on the old todo and add a new one blocked on that lane id.
- When a todo turns ready, ask the user before you start it. Then pass its ticket file's text as
  the `submit_task` task.
- Don't stack a blocked ticket on its blocker's branch.
- Record each lane id or todo id in the ticket's **Lane** line.

When the kernel's diff-size gate parks a lane, the worker has already exited, so the question is
yours. The recommendation the kernel prints is the kernel's, not the worker's. First check the size
against the PR's real base: for a stack whose parent PR merged, run
`git diff --shortstat origin/<default>...<head>` rather than trusting the lane's recorded base. The
gate counts added lines only. Answer "deliver anyway" yourself for a false positive or a cohesive
change. Ask the user only when the change has a real natural seam and you'd recommend a split, and
name the seam. When the user already named a seam for that work, follow their instruction.

## Ticket template

```markdown
# <NN>: <Ticket title>

**What to build:** the end-to-end behavior this ticket makes work, from the user's point of view.
Not a list of changes per layer.

**Blocked by:** the numbers and titles of the tickets that gate this one, or "None".

**Status:** ready

**Tracker:** none, or the issue's id or URL once it's filed.

**Lane:** none, or the agent-kernel lane or todo id once it's handed off.

- [ ] Acceptance criterion 1
- [ ] Acceptance criterion 2
```

Leave out file paths and code. They go stale fast. The exception is a prototype snippet that pins a
decision better than prose can, such as a state machine, a schema or a type. Inline only the part
that carries the decision and say it came from a prototype.

## Red flags

- A ticket that changes one layer and can't be verified on its own.
- A blocking edge that doesn't really gate the work.
- A wide refactor forced into one ticket instead of expand, migrate and contract.
- A ticket named with words the code and docs don't use.
- All the tickets in one file.
- Tickets filed in a tracker the user didn't choose, or filed twice on a rerun.
