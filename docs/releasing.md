# Releasing

A tag is how a skill change reaches workers. The release gate makes one, but only when HEAD's eval result has no regression against the last tag's. A task that finished at the tag and fails at HEAD is a regression, and one is enough to refuse:

```
go run ./tools/release -tag v0.2.0
```

## What it needs

A release needs a clean worktree, a new `vX.Y.Z` tag, every plugin at version `X.Y.Z`, skillcheck passing, and a committed eval result for the pack at HEAD that ran every task in `evals/tasks` as it is now, with no infra failures.

## Bump the plugin versions

In the release PR, before tagging, set `"version"` in every `plugins/*/.claude-plugin/plugin.json` to the new version without the `v`. For `v0.4.0` that is `"0.4.0"`. `claude plugin update` refreshes an installed plugin only when this version changes, so a tag without the bump never reaches installs. The gate refuses to tag and names each `plugin.json` that doesn't match. It doesn't edit them for you. Skillcheck also wants every plugin to have a version and all of them to match.

Bump first, then run the eval. The worker's `plugin.json` is part of the `plugins/factory-worker` tree that results are matched on, so a result from before the bump doesn't count for HEAD. For the same reason the pack always differs from the last tag's, so each release compares against the tag's result.

## What the tag carries

Each tag contains `factory-worker`, `factory-reviewer` and `factory-captain`. Dev lanes load `factory-worker`. Report and review lanes will load `factory-reviewer` from the same pin once agent-kernel supports it in a separate change. Captain sessions install `factory-captain` alongside `factory-reviewer`.

Before releasing, run `go test ./...` and `go run ./tools/skillcheck`. Skillcheck validates all three plugins, including skill metadata, registry ownership, `NOTICE` credits for forked skills and identical `write-like-me` mirrors. It rejects direct rules-file references outside `write-like-me` and delivery commands in either lane plugin.

Results are matched on the git tree of `plugins/factory-worker`. So a result still counts after you commit it, or after a docs-only commit. Each result also records the git hashes of every task it ran (the `evals/tasks/<id>` tree and the fixture bundle's blob, under `defs`). Editing a task's brief, checks or fixture in place retires the results that ran the old one.

That result key and the current tasks cover dev-worker behavior, not reviewer skills or voice quality. A reviewer-only change does not change the result key. Review and voice evals are a follow-up, so a passing release gate is not evidence that those skills were measured.

## What it compares

The latest tag comes from `git ls-remote --tags origin` (`-remote` picks another). The gate fails closed when it can't list them, when that tag is missing here or points somewhere else, or when a newer `v*` tag exists only here. The new tag has to come after it.

The baseline is the result committed in the latest tag's own tree, for that tag's pack. A result committed later can't replace it. The gate compares the two harness by harness, and only for harnesses both ran. It refuses when no harness ran in both. The two runs must have the same tasks with the same hashes.

It refuses when any task that finished in the baseline is in HEAD's `failed`. There is no allowance for failed tasks. The eval runs a failed task up to three times and lists it as failed only when every run failed, so a task that flickers once doesn't count. The gate lists each task that ran more than once with how each run went, whether it passed on a rerun or failed every run. That way a reader can see which tasks flickered. A HEAD result from before reruns has a single run per task, and the gate counts its failures all the same.

The other metrics come from each task's last run, and get no rerun. The gate refuses when one got worse by more than one lane's worth: 1/checked lanes for first pass, 1/lanes for blocking findings and questions per lane (each over the smaller of the two runs), and 1 for rulings. A change of exactly that much passes. Blocking findings aren't compared when only one of the runs had review on. Otherwise it tags HEAD with the comparison, reruns included, in the tag message and pushes the tag. `-push=false` tags without pushing.

A tag that predates the evals (v0.0.1 does) has no results in its tree, and the gate refuses unless you pass `-no-baseline`. Past that, when HEAD's pack is the tag's pack, the worker skills didn't change and there's nothing to compare. Otherwise the gate also refuses without `-no-baseline` when the tasks changed since the tag (one added, removed or edited) or the tag's tree has no complete result for its pack. `-no-baseline` skips the comparison but none of the checks before it.

## Using a CI result

The result can come from a local run or from the [eval workflow](../evals/README.md#in-ci). To use the workflow's, download its artifact into `evals/results/` and commit it:

```
gh run download <run-id> -R venkatsowrirajan/software-factory-skills -n eval-result -D evals/results
```

`gh run list -R venkatsowrirajan/software-factory-skills -w eval.yml` finds the run. Check its `pack` matches `git rev-parse HEAD:plugins/factory-worker` before you commit it.
