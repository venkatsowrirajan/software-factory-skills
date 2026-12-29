# Evals

Each task under `tasks/<id>/task.json` is a small change a worker makes on a fixture repo, modeled on a lane agent-kernel merged. The runner in `tools/eval` gives every task to a real worker and scores what it did.

```json
{"id":"go-clip-utf8","lang":"go","kind":"bug","fixture":"evals/fixtures/go-kit.bundle","base":"bug-clip",
 "task":"<the brief>","checks":["go vet ./...","go test ./..."],"review":true,"timeout_min":20}
```

- `kind` is `feature`, `bug`, `refactor` or `ambiguous`. A bug task's checks fail at its base, and every other task's pass there, so a failed first check is the worker's doing.
- The ambiguous task leaves a real choice open, and should end with a ruling instead of a question.
- `go test ./tools/eval/ -run Fixtures` clones every fixture, runs its checks and validates each `task.json`.

## Running

Run the evals on your machine and commit the result:

```
AK_ALLOW_UNVERIFIED=1 go run ./tools/eval -pack . -harness copilot -parallel 4
AK_ALLOW_UNVERIFIED=1 AK_CLAUDE=maigent-claude go run ./tools/eval -pack . -harness claude
```

It needs `ak`, tmux and a logged-in Copilot CLI or Claude Code. `AK_ALLOW_UNVERIFIED=1` is there for a harness version agent-kernel hasn't verified.

The pack that runs is the committed HEAD of `-pack`, so commit your skill changes first. The runner refuses uncommitted changes to `registry.json` or under `plugins/`, `skills/`, `evals/tasks` or `evals/fixtures`. Each task gets a throwaway kernel home under `evals/.work/`, with the pack pinned and a supervisor of its own. It runs as a `local` lane, with review on when the task's `review` says so, and every worker question gets "Decide yourself and record a ruling." The kernel's diff size, review round limit and no-checks questions take only their listed options and refuse that answer, so the runner answers each by its `Asker` and `Options` in `ak status -json`: "deliver anyway" at the diff size limit, "ship anyway" at the review round limit and "deliver without checks" when a lane has no checks. A lane that finishes only after "ship anyway" counts as a failed run, since its review never came back clean. Each task's last run lists those answers under `gates`. A question whose answer fails five times cancels the lane as an infrastructure failure, rather than waiting out the timeout. The runner never touches `~/.agent-kernel`. When a run ends, the runner stops the session server its supervisor started: the home's tmux server, or with `AK_SESSION_BACKEND=hc` the home's hc core, through `hc server stop`. Then it removes that core's state dir, `herdr-core/<session>` under the `XDG_STATE_HOME` from `AK_HC_ENV`, or else the environment's, or else `~/.local/state`. It leaves alone a core that `AK_HC_SESSION` or `AK_HC_SOCKET` shares, and every other core on the machine. On a shared core it doesn't remove a run's terminals either, so a worker that outlives its cancelled lane can stay running there. A task that runs past its `timeout_min` is cancelled and counts as a failed run, and the run goes on. A task whose run fails runs again, up to three runs in all, each in a fresh home. It's listed in `failed` only when every run failed. A task that ran more than once has every run under `runs`, in order, as `passed` or why it failed. The other numbers come from its last run.

Dev lanes load `factory-worker` from that pin. Report and review lanes load the `review` role, which carries the `factory-reviewer` skills, from the same pin. `factory-captain` is for the driving session, not a lane.

Ctrl-C, SIGINT, SIGTERM or SIGHUP stops the run cleanly. The runner cancels each live lane, stops its supervisor and session servers, starts no more tasks and exits with 128 plus the signal number (130 for Ctrl-C) without writing a result. A clean stop waits for what is in flight, so it can take a few minutes: a `skills pin` or `submit` that is running gets up to 2 minutes, then each lane is cancelled, each supervisor gets up to 30 seconds to exit on SIGTERM, and the tmux and hc stops run. A second signal does a fast cleanup instead: it kills each live supervisor's process group, stops its session servers within 10 seconds and exits. It leaves the run's `evals/.work/run-*` dir behind, so delete that yourself.

`factory-reviewer` contains `review`, `review-pr`, the internal `review-core` and `review-intent`, and the canonical `write-like-me`. The worker and captain plugins carry identical voice-skill copies checked by skillcheck. Current eval tasks measure dev-worker behavior only. Review and voice tasks are a follow-up, so these results do not establish reviewer or voice quality. That includes review-core's check for the same defect in a diff's siblings and its rules for long test runs, which are unmeasured. Two worker rules have no eval task yet either, so they're unmeasured too: validate's long-run and `TIMEOUT` rules, and pr-fix's rule for checks that fail on the base as well.

agent-kernel runs a review lane on the worker's harness unless `-review-harness`, the repo's config or `AK_REVIEW_HARNESS` names another. So a Copilot eval with review on reviews on Copilot, unless your environment sets `AK_REVIEW_HARNESS=claude-code`, and then it needs a working `claude` too. Without the review harness, pass `-no-review`. The result then says `"no_review": true`, and the release gate doesn't compare its blocking findings with a reviewed run's.

`-no-review` alone isn't enough on a machine with no Claude at all. `ak supervise` still resolves `AK_CLAUDE` (default `claude`) when it starts, even when every lane is Copilot. Point it at a binary that does nothing, as the eval workflow does:

```
AK_ALLOW_UNVERIFIED=1 AK_CLAUDE=/usr/bin/true go run ./tools/eval -pack . -harness copilot -no-review
```

`-keep` keeps each task's home and checkout, to look at with `AK_HOME=<home> ak show <lane>`. The homes are under `evals/.work/run-*/<harness>-<task>/home`. A kept home has a copy of your Copilot login in `worker-home/copilot/config.json`, so delete it when you're done.

## In CI

[`eval.yml`](../.github/workflows/eval.yml) runs the Copilot eval when you start it by hand, and on a PR with the `eval` label (when the label is added and on each push after). It installs the Copilot CLI version agent-kernel verified, builds `ak` at the agent-kernel commit in `AK_REF`, and uploads the result as the `eval-result` artifact. CI has no Claude login, so it runs with `-no-review` and `AK_CLAUDE=/usr/bin/true`. Claude evals run locally only.

It needs a repo secret, `COPILOT_GITHUB_TOKEN`. That's a fine-grained PAT with the Copilot Requests permission, owned by an account with a paid Copilot plan. Copilot rejects a PAT from a Copilot Free account, and Free's monthly quota wouldn't cover a full run anyway. Without the secret the job prints a notice and skips. PRs from forks never get secrets, so they skip too. Until there's a paid token, run the Copilot eval locally and commit the result.

Before the eval, the job sends Copilot one prompt, so a token it rejects fails in seconds. After the eval it prints each task's kernel logs. A hand-started run takes `only` (task ids to run) and `peek` (print the worker screens as it goes). [Releasing](../docs/releasing.md#using-a-ci-result) says how to commit a CI result.

## Fixtures

There are two fixture repos, kept as git bundles so they stay small:

- `go-kit.bundle`: a tiny `lanes` CLI in Go. Branch `main`, plus `bug-clip`, where `Clip` counts bytes and a test with accents fails, and `bug-leak`, where three sibling CSV writers each leave their file open when a write fails. Only `WriteStatusCSV` has a failing test. The tests for the other two sit behind the `full` build tag, so `go test ./...` misses them and the `go-csv-close` task's checks (`go test -tags full ./...`) catch a worker that fixes only the writer its brief names. The hidden tests have names a worker won't give its own regression tests, and `TestFixturesGoCSVCloseNeedsEverySibling` checks that a fix of all three with the obvious test names passes. The task relies on the worker brief not listing a lane's checks. If the kernel starts showing them, recheck whether the task still tells a sweeping worker from one that isn't.
- `py-notes.bundle`: a tiny `notes` package in Python. Branch `main`, plus `bug-dedupe`, where `dedupe` compares raw text and a spacing test fails.

To change a fixture, clone it, commit on the branch you need, and write the bundle back with every branch:

```
git clone -q evals/fixtures/go-kit.bundle go-kit
cd go-kit && git checkout -q bug-clip && ...commit... && git checkout -q main
git bundle create ../evals/fixtures/go-kit.bundle --all
```

Clone into a dir git ignores, such as `evals/.work/`.

## Results

`results/<label>.json` holds one run's numbers per harness. `<label>` is the commit's first 12 characters unless you pass `-label`. A run on the other harness that writes the same file, for the same pack and the same tasks, adds to it instead of replacing it. It's keyed by `pack`, a hash of the dev role's skills it ran (each skill's name and dir tree, see [releasing](../docs/releasing.md)), so a commit that only adds results or docs still matches it, and so does moving the skills to another layout. `go run ./tools/release -pack` prints HEAD's key. The release gate in `tools/release` reads these files.

The key covers only the dev role's skills, so it includes `factory-reviewer`'s `write-like-me` and none of the review skills. A reviewer-only edit can reuse the same result key, so do not treat the current release gate as a reviewer eval.

The numbers come from `ak scorecard -json -failures` in each task's home: first pass (of the lanes whose checks ran, the share that passed the first time), blocking review findings per lane, questions per lane, rulings, and the tasks that failed.

`-only` runs some of the tasks. Its result says `"partial": true` and goes to `.work/<label>-partial.json` (or `-out`), never over a complete result. No release counts it.

A task fails on infrastructure when the eval couldn't give the worker a fair run: the fixture clone or `ak skills pin` failed, the supervisor didn't start, `ak submit` refused, `ak status` never showed the lane, or `ak scorecard` failed. Those tasks are listed under `infra` instead of `failed`, and no release counts the result, not even with `-no-baseline`. On a full run the eval then exits nonzero and writes its result to `.work/<label>-infra.json` (or `-out`). A partial run with infra failures still exits 0 and writes to its partial file, like any other partial run.
