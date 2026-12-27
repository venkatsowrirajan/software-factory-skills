# Skill capability tiers and model leases

A skill can hint the capability tier it needs. agent-kernel decides which model
runs it. The pack never names a model, and it doesn't ship routing policy.

The split is simple:

- This pack owns the hints. Each skill, and each review-core agent file, can
  say it needs a `frontier`, `strong` or `fast` model, plus a few named
  constraints.
- agent-kernel owns everything that turns a hint into a model: tier
  definitions, the tier-to-model mapping, any routing table such as
  `roles.json`, overrides, resolution, leases, budgets and escalation.

The agent-kernel catalog design covers that second half:

https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/design/model-catalog.md

Workers stay task-agnostic, so we don't need separate pools for implementers
and reviewers.

## Skills are harness-agnostic

Every step in a skill runs the same on Claude and Copilot. No step may require
one harness, call a command only one harness has, or name a model family. A
hint says what the work needs, not where it runs.

When the two harnesses expose a feature differently, the skill describes the
job ("run each role in a fresh subagent") and each harness does it its own way.
When only one harness has a feature, the step either has an equivalent that
does the same job on both or it doesn't belong in the skill. A tier hint is not
a way around this. agent-kernel resolves a tier on whichever harness the run
uses.

## Tier hints (proposed)

No convention exists yet. We propose an optional `tier` key under the
`metadata` map the frontmatter already allows, with optional `constraints`:

```yaml
---
name: plan
description: ...
metadata:
  tier: frontier
  constraints: [long_context]
---
```

Review-core agent files under
`plugins/factory-reviewer/skills/review-core/agents/` use the same keys in
their own frontmatter. A skill or agent with no hint gets agent-kernel's
default.

A hint is a capability floor, not a quality ranking. Tier names and constraint
names come from the vocabulary agent-kernel publishes. Two constraints cover
what we need today:

- `long_context`: the work reads a large range or many sources at once. Its
  meaning is the catalog's.
- `independent`: a reviewer should run on a different model family than the
  run that wrote the change. agent-kernel binds this to recorded provenance.
  Missing provenance needs a decision, not a guessed family.

The table below is a starting point for the hints, not measured results.
agent-kernel can override any of them in its own table.

| Skill or agent | Tier | Constraints |
|---|---|---|
| `factory-worker:implement` | `strong` | None |
| `factory-worker:pr-fix` | `strong` | None |
| `factory-worker:diagnosing-bugs` | `frontier` | None |
| `factory-worker:simplify` | `strong` | None |
| `factory-worker:validate` | `strong` | None |
| `factory-captain:clarify` | `strong` | None |
| `factory-captain:plan` | `frontier` | `long_context` |
| `factory-captain:grill-me` | `strong` | None |
| `factory-captain:to-tickets` | `strong` | None |
| `factory-captain:diagnostic-reasoning` | `frontier` | None |
| `factory-captain:validation-supervision` | `strong` | None |
| `factory-captain:build-write-like-me` | `strong` | None |
| `write-like-me` (all mirrors) | `strong` | None |
| `factory-reviewer:review-core` | `strong` | None |
| `factory-reviewer:review-intent` | `strong` | None |
| `factory-reviewer:review` | `strong` | None |
| `factory-reviewer:review-pr` | `frontier` | None |
| `review-core/agents/code-reviewer` | `frontier` | `independent`, `long_context` |
| `review-core/agents/silent-failure-hunter` | `frontier` | `independent` |
| `review-core/agents/type-design-analyzer` | `strong` | `independent` |
| `review-core/agents/pr-test-analyzer` | `strong` | `independent` |
| `review-core/agents/comment-analyzer` | `fast` | `independent` |
| `review-core/agents/security` | `frontier` | `independent` |
| `review-core/agents/git-history` | `fast` | `independent` |
| `review-core/agents/prior-pr-history` | `strong` | `independent` |

Mirrored `write-like-me` copies carry the same hint, since mirrors stay
identical file for file. `review-pr` reviews another author's PR, so its
reviewers can drop `independent` when there's no provenance to compare.

review-core's shared passes (the code-review pass and the simplification pass)
have no file of their own. They run under review-core's hint unless agent-kernel
assigns them one. The review-intent pass runs inside review-core too, so its row
matters only if agent-kernel ever runs it as its own child.

## Resolution and execution

agent-kernel reads the hints from the pinned pack, applies its own routing
table, and resolves the result to a model and effort for the active harness.
agent-kernel maps each context (`dev`, `dev.follow`, `review`, `report.pr`)
to its starting skill, and the pack's `registry.json` lists the skills each
role carries. agent-kernel picks the model, effort and capacity for that run. The pack doesn't decide any of that.

The model stays fixed per run. A skill can't switch its own session model, and
resuming a session keeps the same choice.

Reviewer skills fan out to the children they already need. Copilot CLI and
Claude Code both accept a model per subagent, so this works the same on both:

1. The parent asks the kernel worker tool for a lease for each child, naming
   the agent or step.
2. The kernel looks up that child's hint, resolves it and grants the lease.
3. The parent starts the child with the resolved model and effort, the review
   scope and the rules.
4. The lease ends when the child stops, including failure or cancellation. A
   failed spawn releases the unused lease.

The worker-tool API and the lease lifecycle belong to agent-kernel. The parent
still validates findings and owns the final report. Routing doesn't authorize
extra agents or move delivery into worker skills.

## Floors and escalation

agent-kernel owns both. A hint is a floor, so running below it, or dropping
`independent`, needs an explicit decision from the user. Escalation above a
hint is agent-kernel policy too: what triggers it, the per-lane budget and what
happens when no higher tier is free. Escalation starts a fresh run or child
attempt, never a mid-session switch.

## Validation and reporting

Skillcheck runs offline and checks only what the pack owns. Once hints land, it
should check that each hint uses a known tier and constraint name, and that no
skill or agent file names a concrete model ID, a fallback list or a specific
harness. Runtime resolution in agent-kernel checks what's actually available.

Run reports come from agent-kernel. They should include the hint, the resolved
model and effort, the lease, the outcome and usage, so we can tune hints from
observed results. Cost claims are measured or clearly marked as estimates.

## Open decisions

- Where does the tier and constraint vocabulary live for skillcheck? A pinned
  copy of agent-kernel's names keeps checks offline and repeatable, but each
  vocabulary change needs a coordinated update here.
- Should hints for review-core's shared passes live in review-core's
  frontmatter, or only in agent-kernel's table?

Per-model capacity tuning, cost accounting and evals-based tier ranking are
follow-ups for agent-kernel, not skill prompts.
