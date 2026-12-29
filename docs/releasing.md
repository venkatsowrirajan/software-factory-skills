# Releasing

A tag is how a skill change reaches workers. The release gate makes one, but only when HEAD's eval result has no regression against the last tag's. A task that finished at the tag and fails at HEAD is a regression, and one is enough to refuse:

```
go run ./tools/release -tag v0.2.0
```

## What it needs

A release needs a clean worktree, a new `vX.Y.Z` tag, every plugin at version `X.Y.Z`, skillcheck passing, and a committed eval result for the pack at HEAD that ran every task in `evals/tasks` as it is now, with no infra failures.

## Bump the plugin versions

In the release PR, before tagging, run `go run ./tools/release -plugins` so the marketplace plugins link exactly their roles' skills, then set `"version"` in every `plugins/*/.claude-plugin/plugin.json` to the new version without the `v`. For `v0.4.0` that is `"0.4.0"`. `claude plugin update` refreshes an installed plugin only when this version changes, so a tag without the bump never reaches installs. The gate refuses to tag and names each `plugin.json` that doesn't match. It doesn't edit them for you. Skillcheck also wants every plugin to have a version and all of them to match.

The bump doesn't change the pack that results are matched on, so a result from before the bump still counts for HEAD.

## What the tag carries

Each tag contains every skill under `skills/<name>` and the roles in `registry.json`. Dev lanes load the `dev` role. Report and review lanes load the `review` role from the same pin. It carries the review skills, plus `simplify`, `validate` and `gather-evidence`. Captain sessions install `factory-captain` alongside `factory-reviewer` from the marketplace.

The marketplace plugins `factory-worker`, `factory-reviewer` and `factory-captain` carry the `dev`, `review` and `captain` roles. Each `plugins/<plugin>/skills/<name>` is a symlink to `skills/<name>`, written by `go run ./tools/release -plugins`, and Claude Code and the Copilot CLI copy the linked files when they install. v0.5.0 keeps them so existing captain installs keep updating. A later release drops them once captains get their skills from agent-kernel.

Before releasing, run `go test ./...` and `go run ./tools/skillcheck`. Skillcheck validates every skill and the three plugins, including skill metadata, registry entries, `NOTICE` credits for forked skills and plugin links that match the roles. It rejects direct rules-file references outside `write-like-me` and delivery commands in any skill of the `dev` or `review` role.

Results are matched on the dev role's skill set: the sha256 of one `<name> <tree>` line per skill in `registry.json`'s `dev` role, sorted by name, where `<tree>` is the git tree of that skill's dir. The dir is `skills/<name>` when it exists, else `plugins/<plugin>/skills/<name>` for the plugin the skill's registry entry names, the same way agent-kernel finds a role's skills. So a result still counts after you commit it, after a docs-only commit or a version bump, and after the skills move from `plugins/` to `skills/` unchanged.

Older results carry the git tree of `plugins/factory-worker` instead. The gate still reads them, so a tag's older result compares with HEAD's new one. When both refs have a `dev` role, the gate compares their skill set hashes to decide whether the pack changed. A tag with no `dev` role falls back to the worker tree. Each result also records the git hashes of every task it ran (the `evals/tasks/<id>` tree and the fixture bundle's blob, under `defs`). Editing a task's brief, checks or fixture in place retires the results that ran the old one.

That result key and the current tasks cover dev-worker behavior, not reviewer skills or voice quality. A reviewer-only change does not change the result key, except to `write-like-me`, which the dev role loads too. Review and voice evals are a follow-up, so a passing release gate is not evidence that those skills were measured.

## What it compares

The latest tag comes from `git ls-remote --tags origin` (`-remote` picks another). The gate fails closed when it can't list them, when that tag is missing here or points somewhere else, or when a newer `v*` tag exists only here. The new tag has to come after it.

The baseline is the result committed in the latest tag's own tree, for that tag's pack. A result committed later can't replace it. The gate compares the two harness by harness, and only for harnesses both ran. It refuses when no harness ran in both. The two runs must have the same tasks with the same hashes.

It refuses when any task that finished in the baseline is in HEAD's `failed`. There is no allowance for failed tasks. The eval runs a failed task up to three times and lists it as failed only when every run failed, so a task that flickers once doesn't count. The gate lists each task that ran more than once with how each run went, whether it passed on a rerun or failed every run. That way a reader can see which tasks flickered. A HEAD result from before reruns has a single run per task, and the gate counts its failures all the same.

The other metrics come from each task's last run, and get no rerun. The gate refuses when one got worse by more than one lane's worth: 1/checked lanes for first pass, 1/lanes for blocking findings and questions per lane (each over the smaller of the two runs), and 1 for rulings. A change of exactly that much passes.

Blocking findings get a wider band, since they include `should_fix` findings and vary a lot between runs of the same pack. Runs of the v0.4.0 pack had 5, 7 and 7 blocking findings over 11 lanes and runs of the 0.4.1 pack had 9, 5 and 9. With one lane's worth (0.09) as the tolerance, the gate refused v0.4.1 on 0.45 -> 0.82, and it had to be cut with `-no-baseline`. So the gate treats each run's blocking count as Poisson, where the variance is the count itself, and allows two standard deviations of the change: `2 * sqrt(base/base_lanes² + head/head_lanes²)`, or one lane's worth when that is wider. The observed spread within a pack is no wider than that. For 5 -> 9 of 11 lanes the band is 0.68, so it passes. For 5 -> 16 the change is 1.00 and the band 0.83, so it refuses. That makes the gate catch only a jump well past the noise: from 5 of 11 lanes it refuses at 14, and from 20 it refuses at 35. The other metrics keep the one-lane tolerance. Blocking findings aren't compared when only one of the runs had review on. Otherwise it tags HEAD with the comparison, reruns included, in the tag message and pushes the tag. `-push=false` tags without pushing.

A tag that predates the evals (v0.0.1 does) has no results in its tree, and the gate refuses unless you pass `-no-baseline`. Past that, when HEAD's pack is the tag's pack, the worker skills didn't change and there's nothing to compare. Otherwise the gate also refuses without `-no-baseline` when the tasks changed since the tag (one added, removed or edited) or the tag's tree has no complete result for its pack. `-no-baseline` skips the comparison but none of the checks before it.

## Using a CI result

The result can come from a local run or from the [eval workflow](../evals/README.md#in-ci). To use the workflow's, download its artifact into `evals/results/` and commit it:

```
gh run download <run-id> -R venkatsowrirajan/software-factory-skills -n eval-result -D evals/results
```

`gh run list -R venkatsowrirajan/software-factory-skills -w eval.yml` finds the run. Check its `pack` matches `go run ./tools/release -pack` before you commit it.

## Updating a captain install

Lanes pick up a release once you pin its tag. A captain session doesn't: it runs the plugins installed in the harness, and pulling the marketplace clone doesn't refresh them. After a release, update the installed plugins.

In Claude Code:

```
claude plugin marketplace update software-factory-skills
claude plugin update factory-captain@software-factory-skills
claude plugin update factory-reviewer@software-factory-skills
```

In the Copilot CLI:

```
copilot plugin marketplace update software-factory-skills
copilot plugin update factory-captain@software-factory-skills
copilot plugin update factory-reviewer@software-factory-skills
```

An update copies the new files only when `plugin.json`'s version changed, which is why every release bumps it. A running captain session keeps the skills it started with, so start a new session after updating.
