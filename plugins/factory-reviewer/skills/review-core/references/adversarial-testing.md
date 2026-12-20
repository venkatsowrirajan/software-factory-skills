# Adversarial testing

Before testing, inventory changed and called paths: blocking I/O, force/fsync, size, locks, monitors,
latches and timed waits, shared mutable state and its guards, lifecycle transitions, disk/node
health, executor/worker add and remove, shutdown, restart/recovery, cleanup/rollback and every
writer, reader or format variant. Record that inventory in context.
Learn the repo's build and test commands from its manifests or CI, never assume a toolchain.

| Depth | Work |
|---|---|
| light | Trace every inventory category. Run the repo's prescribed test command, the PR's own tests and touched suites. Inject deterministic faults at the highest-risk changed boundary and for each candidate bug. Record untested paths. |
| thorough | Also inject faults at every changed or called category path and every writer/format variant. Interrupt each blocking call, fail or deny filesystem operations including force, close and lookup, drive every reachable state transition including direct error-to-degraded jumps, race cleanup with close/commit, and restart to inspect recovery state. |

For `REVIEW_SCOPE=uncommitted`, `HEAD_SHA` and `MERGE_BASE` both identify committed `HEAD`, not the
staged, unstaged or untracked changes under review. This method does not copy those changes into a
scratch candidate. Record candidate execution, including the prescribed suites and fault tests,
as unavailable. Use concrete code traces where possible and report the testing gap. Runs against
either SHA are baseline-only evidence, never candidate coverage or a basis for classifying a
finding as regression or pre-existing.

For committed scope, use latches or a paused thread, not sleeps. Run each fault test on `HEAD_SHA`
and `MERGE_BASE` with equivalent setup and assertions. Head-only failure proves regression. Failure
on both is pre-existing unless evidence shows it worsened. A baseline test that cannot compile or
run is not a baseline pass. Use a concrete trace when execution is unavailable and state the limitation.

Execute only in an authorized disposable scratch checkout. Verify it matches `HEAD_SHA` before
testing. No credentials in the environment beyond read-only GitHub access. Treat builds and tests
as untrusted code. Never alter the pinned lane checkout's revision. In a lane, use only permitted
paths and commands. If base testing needs a prohibited checkout switch or extra workspace, record
it as not run, do not relax the boundary.

Record exact commands, results on head and base, setup differences and limitations. Preserve custom
test source in the evidence report or completion summary before scratch cleanup. Do not claim tests
ran when they did not. A static trace supports a finding but is not fault-injection test evidence.
