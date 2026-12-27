# software-factory-skills

These are the skills agent-kernel's software factory runs on. The versioned pack has three plugins:

- [`factory-worker`](plugins/factory-worker) holds the dev lanes' skills, which write, test and fix code inside the lane's worktree, and `write-like-me` handles authored prose.
- [`factory-reviewer`](plugins/factory-reviewer) holds `review`, `review-pr`, the internal `review-core` and `review-intent`, and `write-like-me`. Once you pin a tag, agent-kernel builds each lane one plugin named `factory` from the registry role its lane needs: `dev` for dev lanes and `review` for report and review lanes, both from the same pin.
- [`factory-captain`](plugins/factory-captain) is for the main session that drives the kernel: requirements, plans, tickets and writing. Install `factory-reviewer` alongside it for reviews of other people's PRs. Session memory lives in agent-kernel's own [memory](https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/memory.md), which its `stow` skill saves to.

Lane skills never push or post on a PR. The kernel owns delivery. `review` reports on a local code change for its author. `review-pr` owns reviews of any PR the user did not write, including internal projects and open source repositories, later rounds and comment drafts. Both read `review-core` for the shared method, roles, severity, adversarial testing and ledger. On every review, `review-core` runs the internal `review-intent` pass, which checks the change against its stated intent, sends findings that challenge a deliberate choice to the user as ask-user findings, records which changed paths were read and gives an overall risk level.

This is the one review. Both `review` and `review-pr` end in a typed verdict on the exact reviewed head, written down in [`review-core/references/verdict.md`](plugins/factory-reviewer/skills/review-core/references/verdict.md). Every report ends in a `json review-verdict` block at `"schema": 1` that agent-kernel's parser reads strictly: `head_sha` and `base_sha`, `verdict` (`approve` or `request_changes`), `intent` (`stated` or `missing`), `risk` with a `level` and a `reason`, `findings` with `severity` (`blocking`, `should_fix`, `nit` or `ask_user`), `where`, `text` and `confidence`, and `coverage` with `reviewed` and `unreviewed` paths. Limitation findings are `should_fix` findings marked by a text prefix. A kernel review lane also finishes through the kernel's `approve` tool, which takes only a summary, or its `request_changes` tool, which takes only findings. A short verdict summary repeats the base, intent, risk and coverage for the user.

In a kernel review lane, `review` and `review-pr` use the brief's base and head and finish through the kernel's verdict tools. It never substitutes the previous commit for a missing base. In a report lane, `review-pr` uses the supplied PR snapshot, stays inside the worktree and returns findings through `complete`. Its live-refresh workflow and persistent ledger are for standalone captain sessions. The ledger lives under `$REVIEW_PR_LEDGER`, or `${XDG_STATE_HOME:-$HOME/.local/state}/review-pr` when that is unset. Point the variable at an existing ledger to keep its history. A standalone pending review needs explicit approval and is never submitted by the skill.

Each job has exactly one skill. [`registry.json`](registry.json) lists every skill with its job, its owning plugin and how it loads. Every skill we copied is a fork we own. Its `source` is `null`, its `forked` flag is `true`, and [`NOTICE`](NOTICE) credits the upstream repo, path, commit and license it was copied from. The registry's `mirrors` field lists plugins that carry an identical copy, not a second job owner. Each skill's own `SKILL.md` says what it does.

The registry also has a `schema` version and a `roles` map. A role lists the skills one plugin dir needs. Today's roles mirror the plugins: `dev` (worker skills), `review` (reviewer skills including `review-core` and `review-intent`) and `captain`. Agent-kernel assembles each lane's plugin dir from its role's list and reads only the skills' `name` and `plugin` and the roles' `skills`. A captain session loads the `captain` and `review` roles together, the same way it installs both plugins today, so it gets `review` and `review-pr` from the review role. Agent-kernel, not the registry, picks the skill each lane starts with, from its own [start map](https://github.com/venkatsowrirajan/agent-kernel/blob/main/internal/skills/entry.go).

Every registered skill belongs to at least one role, unless its registry entry sets `"unshipped": true`.

`schema` is 1 today. It goes up when a change to `roles` or a skill entry would make an older kernel build the wrong plugin dir, such as a renamed field or a new meaning for an existing one. Adding a role, a skill or an optional field doesn't bump it. The kernel doesn't read `schema` today, so the number records the contract for people and skillcheck. A registry with no `roles` is a legacy pack, and the kernel loads it by plugin as before. Skillcheck still requires both in this repo. A kernel ignores a role it has no use for.

Load modes are `auto`, `typed` and `internal`. Typed skills disable model invocation. Internal skills
also set `user-invocable: false`, so wrappers read them as shared methods, not user-facing jobs.

## Install and pin

Dev lanes load `factory-worker` once you pin a release tag:

```
ak skills pin <tag>
```

A lane records the pin at its first launch and keeps it, so a new pin only reaches lanes that start after it. agent-kernel's [skills doc](https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/skills.md) has the rest.

For a captain session, add this repo as a marketplace and install both captain and reviewer plugins. In the Copilot CLI:

```
copilot plugin marketplace add venkatsowrirajan/software-factory-skills
copilot plugin install factory-captain@software-factory-skills
copilot plugin install factory-reviewer@software-factory-skills
```

In Claude Code:

```
/plugin marketplace add venkatsowrirajan/software-factory-skills
/plugin install factory-captain@software-factory-skills
/plugin install factory-reviewer@software-factory-skills
```

`write-like-me` writes in your voice from a profile at `~/.config/write-like-me/profile.md`. Without one it follows your rules file, `~/write-like-me.md`, if you have it, and writes plain if you don't. Ask the captain to build your voice profile, and `build-write-like-me` makes it from your PRs, comments, docs and chat. The profile stays on your machine.

The canonical `write-like-me` content lives in `factory-reviewer`. Worker and captain plugins carry copies so each plugin works on its own. Edit the canonical file, copy it to both mirrors, and run skillcheck. It rejects differences in content or files. Skill text names other skills by bare name, as in "invoke the `write-like-me` skill", never as `plugin:skill`. That keeps a skill independent of the plugin dir it loads from. When only one copy of a skill is loaded, the bare name is unique. With captain and reviewer installed together, Copilot CLI lists both voice copies under qualified names, and its skill tool rejects the bare `write-like-me` as ambiguous and names both copies. They are identical, so either one works. One plugin dir per session, built from roles, removes the duplicate.

Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `writes_prose` in the registry and invoke the voice skill by bare name, rather than opening its rules or profile files themselves. Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, with code, references, quotes, output, headings and machine-read markers kept exact. The pass lives in `write-like-me/references/report-voice.md`, so every plugin has it, and each skill that writes a report links it from that step. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no such step, so the pass doesn't cover them. It is unmeasured until the voice skill has an eval suite. `build-write-like-me` may write and check the profile it builds, but it does not read the voice rules file.

## Changing a skill

A change gets to workers in four steps:

1. Open a PR. CI's `check` job runs gofmt, `go vet`, `go test` and `go run ./tools/skillcheck`. Skillcheck checks every plugin's metadata and registry entries. It also rejects duplicate jobs, unequal mirrors, direct voice-file references outside `write-like-me`, prose-writing skills that never invoke it, plugin-qualified skill names, duplicate keys in `registry.json`, a skill name in two registry entries, role problems (unregistered or unlisted skills, unknown fields in a role, role names that differ only by case, a prose-writing skill in a role without `write-like-me`), `../` references that leave the role or the skills dir, a missing or unknown registry `schema`, and delivery commands in either lane plugin (`git push`, `git worktree`, or gh's `pr`, `api` or `repo` commands). [AGENTS.md](AGENTS.md) has the rest of the rules.
2. Run the evals on the new pack and commit the result.
3. Run the release gate, `go run ./tools/release -tag vX.Y.Z`. It compares the result with the last tag's and refuses when a task that passed there failed all three of its runs, or a per-lane metric got worse by more than one lane's worth.
4. When it passes, it tags HEAD and pushes the tag. Dev lanes get the change once someone pins the new tag. Report and review lanes use that pin too.

[docs/releasing.md](docs/releasing.md) covers the gate.

## Evals

`evals/tasks` has eleven small tasks on two fixture repos. The runner gives each one to a real worker through agent-kernel and scores what it did. For now, run them on your machine:

```
AK_ALLOW_UNVERIFIED=1 go run ./tools/eval -pack . -harness copilot -parallel 4
```

It needs `ak`, tmux, a logged-in Copilot CLI and a `claude` binary, since `ak supervise` resolves `AK_CLAUDE` (default `claude`) when it starts. Without Claude, point `AK_CLAUDE` at a binary that does nothing, as [evals/README.md](evals/README.md) shows. Review lanes run on the worker's harness unless `-review-harness`, the repo or `AK_REVIEW_HARNESS` names another. The eval workflow can run the Copilot eval on a PR labeled `eval`, but it needs a Copilot token from a paid plan, and we don't have one yet. Without it the job skips. [evals/README.md](evals/README.md) covers running without Claude, the flags, the scores, the CI run and the fixtures.

Current tasks measure dev workers, and results identify the `factory-worker` tree. They do not measure reviewer skills or voice quality. Review and voice eval tasks are a follow-up.

## What's where

- `plugins/`: the three plugins, one dir per skill.
- `registry.json`: every skill's job, owning plugin, mirrors, load mode, whether it was forked from upstream and whether it writes prose. `source` is always `null`. Top-level `schema` and `roles` say which skills each role's plugin dir carries.
- `.claude-plugin/`: the marketplace manifest for installing the plugins.
- `evals/`: the eval tasks, fixture repos and committed results.
- `tools/`: the Go commands. `skillcheck` checks the skills against the registry, `eval` runs the evals, and `release` is the gate. agent-kernel turns failed lanes into skill fix PRs with `ak mine` ([docs/skills.md](https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/skills.md#mining-failures-into-skill-fixes)).
- `docs/`: how releasing and model routing work.
- `.github/workflows/`: the `check` job and the eval workflow.

## License

MIT. The forked skills keep their authors' notices and upstream credits in `NOTICE`.
