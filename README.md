# software-factory-skills

These are the skills [agent-kernel](https://github.com/venkatsowrirajan/agent-kernel)'s software factory runs on. agent-kernel supervises background coding lanes. This pack tells the workers in those lanes how to do the work, and gives the captain session that drives the kernel its planning, review and writing skills. [VISION.md](VISION.md) says what the pack is for.

## What's in the pack

Every skill lives once, in [`skills/<name>/`](skills). [`registry.json`](registry.json) lists every skill with its one job, and its roles are the only grouping: they say which skills each kind of lane or session loads.

| Role | Skills | Used by |
|---|---|---|
| `dev` | `implement`, `simplify`, `validate`, `pr-fix`, `diagnosing-bugs`, `gather-evidence`, `write-like-me` | dev lanes |
| `review` | `review`, `review-pr`, internal `review-core` and `review-intent`, `simplify`, `validate`, `gather-evidence`, `write-like-me` | report and review lanes |
| `captain` | `clarify`, `plan`, `grill-me`, `to-tickets`, `diagnostic-reasoning`, `investigate`, `build-write-like-me`, `write-like-me` | the captain session |

Lane skills never push or post on a PR. The kernel owns delivery. `review` reviews a local change for its author, and `review-pr` reviews a PR the user didn't write. Both use the shared method in `review-core` and end in the typed verdict in [`review-core/references/verdict.md`](skills/review-core/references/verdict.md): a `json review-verdict` block that agent-kernel parses strictly, with `head_sha` and `base_sha`, `verdict`, `intent` (`stated` or `missing`), `risk`, `findings` with `severity` (`blocking`, `should_fix`, `nit` or `ask_user`), and `coverage` with `reviewed` and `unreviewed` paths. That is schema 1. A re-review whose brief lists prior finding ids ends in schema 2, which adds `prior`: each listed id with its status, `fixed`, `open` or `withdrawn`.

[docs/registry.md](docs/registry.md) covers the registry's fields, roles, load modes and schema.

## Writing in your voice

`write-like-me` writes in your voice from a profile at `~/.config/write-like-me/profile.md`, or from your rules file `~/write-like-me.md` when there's no profile, and plain when there's neither. Ask the captain to build a profile, and `build-write-like-me` makes one from your PRs, comments, docs and chat. The profile stays on your machine. Every role carries `write-like-me`, so it works in every lane and plugin.

Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `writes_prose` in the registry and invoke the voice skill by bare name, rather than opening its rules or profile files themselves. Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, with code, references, quotes, output, headings and machine-read markers kept exact. The pass lives in `write-like-me/references/report-voice.md`, so every plugin has it, and each skill that writes a report links it from that step. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no such step, so the pass doesn't cover them. It is unmeasured until the voice skill has an eval suite. `build-write-like-me` may write and check the profile it builds, but it does not read the voice rules file.

## How agent-kernel loads it

Workers load no pack until you pin a release tag, from the shell or with the captain's `pin_skills` tool:

```
ak skills pin <tag>
```

The pin records the tag and its commit and clones it under the kernel's home. Each lane launch then builds one plugin named `factory` from the registry role its lane needs: dev lanes get the `dev` role (the `factory-worker` skills), and report and review lanes get the `review` role (the `factory-reviewer` skills), from the same pin. Judge lanes load no pack. A lane keeps the version it first launched with, so a new pin reaches only lanes that start after it. The pack names the skill each trigger starts, such as `implement` for `clear_change` or `pr-fix` for `pr_ci_failure`, through the `entry` triggers in `registry.json`, and agent-kernel decides when a trigger fires. The kernel's review of a lane's change starts from `implement`'s default `done` move instead of a trigger. Until agent-kernel [#424](https://github.com/venkatsowrirajan/agent-kernel/issues/424) lands, the kernel keeps a matching table of its own and logs when the graph disagrees. `registry.json` declares the [pack contract](https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/pack-contract.md) version it is written against. agent-kernel's [skills doc](https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/skills.md) and the [pack contract](https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/pack-contract.md#start-contexts) have the details, and [`internal/skills/entry.go`](https://github.com/venkatsowrirajan/agent-kernel/blob/main/internal/skills/entry.go) and [`internal/skills/contract.go`](https://github.com/venkatsowrirajan/agent-kernel/blob/main/internal/skills/contract.go) have the code.

A split of the API between the kernel and this pack is planned in agent-kernel [#428](https://github.com/venkatsowrirajan/agent-kernel/issues/428) and [#429](https://github.com/venkatsowrirajan/agent-kernel/issues/429). The pack contract above is built, and so is phase 1 of the kernel's [app split](https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/design/kernel-app-split.md) (`internal/app`). The rest is still open.

## Using it standalone

The roles also install on their own, from this repo as a marketplace. Each marketplace plugin carries one role: `factory-worker` the `dev` role, `factory-reviewer` the `review` role and `factory-captain` the `captain` role. A captain session installs `factory-captain` and `factory-reviewer` together. Install `factory-worker` the same way to run the worker skills by hand.

The plugin dirs hold no skills of their own. `plugins/<plugin>/skills/<name>` is a symlink to `skills/<name>`, and Claude Code and the Copilot CLI copy the linked files when they install a plugin. `go run ./tools/release -plugins` writes the links from the roles, and skillcheck fails when they're out of date. The marketplace plugins are kept for v0.5.0 so `claude plugin update factory-captain@software-factory-skills` keeps working. They go once captains get their skills from agent-kernel.

In Claude Code:

```
/plugin marketplace add venkatsowrirajan/software-factory-skills
/plugin install factory-captain@software-factory-skills
/plugin install factory-reviewer@software-factory-skills
```

In the Copilot CLI:

```
copilot plugin marketplace add venkatsowrirajan/software-factory-skills
copilot plugin install factory-captain@software-factory-skills
copilot plugin install factory-reviewer@software-factory-skills
```

Claude Code names a skill by its plugin, as in `factory-reviewer:review-pr`. Copilot CLI uses the bare name, `review-pr`. An installed plugin updates only through the harness's plugin update, and only when its version changes. [docs/releasing.md](docs/releasing.md#updating-a-captain-install) has the update commands.

## Changing a skill and releasing

1. Open a PR. CI's `check` job runs gofmt, `go vet ./...`, `go test ./...` and `go run ./tools/skillcheck`. [docs/registry.md](docs/registry.md#what-skillcheck-checks) sums up what skillcheck enforces, and [AGENTS.md](AGENTS.md) has the working rules.
2. In the release PR, bump `"version"` in every `plugins/*/.claude-plugin/plugin.json`, then run the evals on the new pack and commit the result. [evals/README.md](evals/README.md) says how:

   ```
   AK_ALLOW_UNVERIFIED=1 go run ./tools/eval -pack . -harness copilot -parallel 4
   ```

3. Run the release gate, `go run ./tools/release -tag vX.Y.Z`. It compares HEAD's result with the last tag's and refuses on a regression. When it passes, it tags HEAD and pushes the tag.
4. Pin the new tag. Lanes pick it up from then on. Captain installs need a plugin update.

[docs/releasing.md](docs/releasing.md) covers the gate and what it compares. The evals measure dev workers only. Reviewer and voice evals are a follow-up.

## What's where

- `skills/`: every skill, one dir each.
- `plugins/`: the three marketplace plugins, each a `plugin.json` and links to its role's skills.
- `registry.json`: every skill's job, load mode and roles ([docs/registry.md](docs/registry.md)).
- `.claude-plugin/`: the marketplace manifest.
- `evals/`: the eval tasks, fixture repos and committed results.
- `tools/`: the Go commands. `skillcheck` checks the skills against the registry, `eval` runs the evals, and `release` is the gate.
- `docs/`: [releasing](docs/releasing.md), [the registry](docs/registry.md) and [model routing](docs/model-routing.md).
- `.github/workflows/`: the `check` job and the eval workflow.

## License

MIT. The forked skills keep their authors' notices and upstream credits in [`NOTICE`](NOTICE).
