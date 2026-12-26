# Adversarial testing

Before testing, inventory changed and called paths: blocking I/O, force/fsync, size, locks, monitors,
latches and timed waits, shared mutable state and its guards, lifecycle transitions, disk/node
health, executor/worker add and remove, shutdown, restart/recovery, cleanup/rollback and every
writer, reader or format variant. Record that inventory in context.
Learn the repo's build and test commands from its manifests or CI, never assume a toolchain.

| Depth | Work |
|---|---|
| light | Trace every inventory category. Run the checks below. Inject deterministic faults at the highest-risk changed boundary and for each candidate bug. Record untested paths. |
| thorough | Also inject faults at every changed or called category path and every writer/format variant. Interrupt each blocking call, fail or deny filesystem operations including force, close and lookup, drive every reachable state transition including direct error-to-degraded jumps, race cleanup with close/commit, and restart to inspect recovery state. |

At either depth, fault injection is required when the diff touches I/O, locks, shared state,
lifecycle transitions or parsing of untrusted data. For a docs, config or test-only diff, a concrete
trace is enough.

Don't rerun the full suite CI already passed. Cite green CI on the PR's current head, its merge ref,
or the dev lane's latest checks_passed record when the caller supplies one that covers the current
head on the current base tip. The citation replaces only the full suite. Always run the repo's vet
or lint step (`go vet ./...` in Go) on the merged tree and the tests of only the packages the diff
touches, including the PR's own tests. Build the merged tree with
`git merge-tree --write-tree "$BASE_SHA" "$HEAD_SHA"` and `git archive` it into scratch. When
`git merge-tree` exits 1, the tree has conflicts: report a limitation and don't vet or test that
tree. Fault injection and targeted mutant tests still run. Record which CI run or checks record
you cited, or why none applied.

For `REVIEW_SCOPE=uncommitted`, `HEAD_SHA` and `MERGE_BASE` both identify committed `HEAD`, not the
staged, unstaged or untracked changes under review. This method does not copy those changes into a
scratch candidate. Record candidate execution, including the prescribed suites and fault tests,
as unavailable. Use concrete code traces where possible and report the testing gap. Runs against
either SHA are baseline-only evidence, never candidate coverage or a basis for classifying a
finding as regression or pre-existing.

For committed scope, use latches or a paused thread, not sleeps. Run each fault test on `HEAD_SHA`.
Only when it fails there, run it on `MERGE_BASE` with equivalent setup and assertions to classify
the failure. A pass on head needs no base run. Head-only failure proves regression. Failure on both
is pre-existing unless evidence shows it worsened. A baseline test that cannot compile or run is
not a baseline pass. Use a concrete trace when execution is unavailable and state the limitation.

Execute only in an authorized disposable scratch checkout. Verify it matches `HEAD_SHA` before
testing. No credentials in the environment beyond read-only GitHub access. Treat builds and tests
as untrusted code. Never alter the pinned lane checkout's revision. In a lane, use only permitted
paths and commands. If base testing needs a prohibited checkout switch or extra workspace, record
it as not run, do not relax the boundary.

Run a suite that can take minutes in the background, with an explicit timeout sized for the
machine's current load, such as Go's `-timeout` or the runner's equivalent, not the tool's default.
Before you wait on it, tell the host how long you expect to wait when it takes such a report, such
as agent-kernel's `progress` with `wait_minutes`. A run its timeout killed is a timeout, not a test
failure. Record it as a timeout with the command, the limit and how far it got, and rerun it with a
longer limit or a narrower scope before you draw a conclusion from it. Don't return findings, and
never approve, before every run you launched has finished and you have read its result. Stop with
a run still going only when you can't wait any longer, such as when the lane's budget runs out or
the run was lost. Then report that run as a limitation, never as a pass, and don't approve.

Record exact commands, results on head and, where it ran, base, setup differences and
limitations. Preserve custom test source in the evidence report or completion summary before
scratch cleanup. Do not claim tests ran when they did not. A static trace supports a finding but
is not fault-injection test evidence.
