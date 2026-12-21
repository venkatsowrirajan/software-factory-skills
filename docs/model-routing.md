# Skill capability tiers and model leases

Skills declare the capability a task needs. The agent-kernel model catalog
resolves that requirement and reserves execution capacity. Workers stay
task-agnostic, so we don't need separate pools for implementers and reviewers.

Skills and role prompts name a tier, such as `frontier`, `strong` or `fast`,
plus optional constraints. They never name a concrete model.
The companion catalog design owns concrete models, tier definitions,
resolution, leases and budgets:

https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/design/model-catalog.md

## Role requirements

One `roles.json` at the repo root ships with the pinned skill pack.
A separate file makes all role requirements easy to inspect without spreading
policy across frontmatter. It also keeps execution requirements out of
`registry.json`, which owns skill names, jobs and provenance.

Entries use qualified skill keys. Reviewer keys add the agent name from
`plugins/factory-reviewer/skills/review-core/agents/`.
Each entry has a tier and optional constraints:

```json
{
  "schema_version": 1,
  "roles": {
    "factory-worker:implement": {"tier": "strong"},
    "factory-reviewer:review-core/code-reviewer": {
      "tier": "frontier",
      "constraints": {
        "not_family": "implementer",
        "long_context": true
      }
    }
  }
}
```

These are starting requirements, not measured quality rankings.
Each tier is the role's capability floor.

| Role key | Tier | Constraints |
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
| `factory-captain:stow` | `fast` | None |
| `factory-captain:diagnostic-reasoning` | `frontier` | None |
| `factory-captain:validation-supervision` | `strong` | None |
| `factory-captain:build-write-like-me` | `strong` | None |
| `factory-reviewer:write-like-me` | `strong` | None |
| `factory-reviewer:review-core` | `strong` | None |
| `factory-reviewer:review` | `strong` | None |
| `factory-reviewer:review-pr` | `frontier` | None |
| `factory-reviewer:review-core/code-reviewer` | `frontier` | `not_family: implementer`, `long_context` |
| `factory-reviewer:review-core/silent-failure-hunter` | `frontier` | `not_family: implementer` |
| `factory-reviewer:review-core/type-design-analyzer` | `strong` | `not_family: implementer` |
| `factory-reviewer:review-core/pr-test-analyzer` | `strong` | `not_family: implementer` |
| `factory-reviewer:review-core/comment-analyzer` | `fast` | `not_family: implementer` |
| `factory-reviewer:review-core/security` | `frontier` | `not_family: implementer` |
| `factory-reviewer:review-core/git-history` | `fast` | `not_family: implementer` |
| `factory-reviewer:review-core/prior-pr-history` | `strong` | `not_family: implementer` |
| `factory-reviewer:review-core/code-review` | `frontier` | `long_context` |
| `factory-reviewer:review-core/simplification` | `strong` | None |
| `factory-reviewer:review-core/code-review-xhigh` | `frontier` | None |

`not_family` refers to recorded model provenance, not a model ID.
The app binds `implementer` to the contributing implementation runs. Resolution
excludes their model families. Missing provenance requires a decision,
not a guessed family. `long_context` uses the catalog's capability definition.
`review-pr` can omit the family constraint when no such provenance exists.
Mirrored `write-like-me` skills use the canonical reviewer key.

## Resolution and execution

The app selects the run's role and passes its tier and bound constraints to
the kernel at launch. The kernel treats the role as a reporting label.
It resolves the requirement, reserves a capacity slot and supplies the model
and effort to the execution adapter. It doesn't read `roles.json` or interpret
skill jobs. Only subagents acquire leases.

| Run kind | Role key |
|---|---|
| Dev implementation | `factory-worker:implement` |
| PR follow-up | `factory-worker:pr-fix` |
| Review of the author's change | `factory-reviewer:review` |
| Report reviewing another author's PR | `factory-reviewer:review-pr` |
| Other report or planning task | The selected skill's qualified key |

The model stays fixed per run. `implement` and `pr-fix` normally use the launch
choice for sustained editing and testing. A captain can delegate a bounded
implementation task or `plan` step instead. A skill can't switch its own
session model. Resuming a session preserves that choice.

Reviewer skills apply requirements to the children they already need.
Copilot CLI and Claude Code both accept a model per subagent:

1. The parent reads each selected role's requirement from the pinned table.
2. The kernel worker tool resolves it and grants a lease before fan-out, using
   the active execution CLI and required provenance.
3. The parent spawns the child with the resolved model, supported effort,
   review scope and rules. Its execution ID is associated with the lease.
4. The lease ends after execution stops, including failure or cancellation.
   A failed spawn releases the unused lease.

The worker-tool API and lease lifecycle belong to the catalog design.
Retries reuse the lease for one child attempt. Capacity is reserved only for
work ready to start. The kernel reconciles abandoned leases with execution
state before reclaiming capacity.

`review-core` owns the independent passes shared by both review wrappers.
Under `factory-reviewer:review-core/`, `code-review` selects the CLI's code-review
agent, `simplification` the read-only pass, and `code-review-xhigh` the supported
Claude `/code-review xhigh` command. These are step keys, separate from the
eight agent-file keys. Each executing child has its own lease. A task call
doesn't switch CLIs. The adapter checks model IDs and effort options.

The parent still validates findings and owns the final report. Routing doesn't
authorize extra agents or move delivery into worker skills.

## Floors and escalation

An unavailable reviewer floor asks the user with the blocked role and unmet
constraints. A lower tier or removed family exclusion needs an explicit decision.

Escalating one adjacent tier on deterministic evidence is automatic within
the per-lane budget, which defaults to zero. The app owns escalation triggers.
The kernel checks the evidence and remaining budget. A configured repair-attempt
limit with recorded test failures is one possible trigger, not a model's opinion.
Declared subagent tiers are pre-approved and don't spend this budget.
Frontier reviewers declared by `review-core` therefore need no escalation.
The budget covers only moves above the skill's declared tier.

Escalation starts a fresh run or child attempt, never a mid-session change.
The next attempt starts after partial edits are reconciled, with the same
constraints. An exhausted budget or unavailable higher tier asks the user.

## Validation and reporting

Skillcheck validates `roles.json` against a versioned catalog contract.
It checks enabled skill roles, the eight agent names and the three shared pass
keys against their registered owners and `review-core`'s declared steps.
Unknown roles, empty or unknown tiers, invalid constraints, concrete model IDs
and model fallback lists fail the check. It runs offline.
Runtime resolution checks actual availability.

Run reports include the role, tier, constraints, table revision and capacity
reservation. Child reports include their lease IDs. Both include the catalog
version, confirmed model and effort, outcome, usage and escalation evidence.
Unavailable usage stays unknown. This gives the user observed results for
tuning requirements, without putting operational metadata in postable drafts.
Cost claims are measured or clearly marked as estimates.

## Rollout and open decisions

Phase 1 covers reviewer roles once catalog resolution and tracked leases work
on both Claude and Copilot. Parent choices stay unchanged. App launch
requirements and bounded planning or implementation children follow once that
contract works end to end.

- How should plugins receive the root table? A generated, checked copy avoids
  separate policy, at the cost of a packaging check.
- How should skillcheck receive the catalog schema? A pinned offline contract
  makes checks repeatable but requires coordinated version updates.
- Which deterministic events authorize escalation? The app defines a small
  accepted set, and the kernel validates the evidence.

Per-model capacity tuning, cost accounting and evals-based tier ranking are
follow-ups. They belong with the catalog, not in skill prompts.
