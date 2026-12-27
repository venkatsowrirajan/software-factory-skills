# The registry

[`registry.json`](../registry.json) lists every skill in the pack, one entry per skill, plus a `schema` version and a `roles` map. Skillcheck (`go run ./tools/skillcheck`) holds the repo to it, and [AGENTS.md](../AGENTS.md) has the full list of rules it enforces.

## Skill entries

Each entry gives the skill's `name`, its one `job`, the `plugin` that owns it and its `load` mode. Each job has exactly one skill. Each skill's own `SKILL.md` says what it does.

- `source` is always `null`. Every skill we copied is a fork we own and sets `"forked": true`. [`NOTICE`](../NOTICE) credits the upstream repo, path, commit and license it came from. We don't track upstream drift.
- `mirrors` lists plugins that carry an identical copy, not a second owner. Today only `write-like-me` has mirrors: it's canonical in `factory-reviewer` and copied into `factory-worker` and `factory-captain`, so each plugin works on its own. Edit the canonical copy, copy it to both mirrors and run skillcheck, which rejects any difference.
- `writes_prose: true` marks a skill that writes prose for people. It must invoke the `write-like-me` skill by bare name.
- `unshipped: true` lets a registered skill sit outside every role.

Load modes are `auto`, `typed` and `internal`. A typed skill sets `disable-model-invocation: true`, so it runs only when someone types it. An internal skill also sets `user-invocable: false`. It's a shared method other skills read, like `review-core` and `review-intent`, not a user-facing job.

Skill text names other skills by bare name, as in "invoke the `write-like-me` skill", never as `plugin:skill`, so a skill works from whichever plugin dir loads it. With captain and reviewer installed together, Copilot CLI lists both voice copies under qualified names and rejects the bare name as ambiguous. They're identical, so either one works.

## Roles

A role lists the skills one plugin dir needs. Today's roles mirror the plugins: `dev` (worker skills), `review` (reviewer skills, including `review-core` and `review-intent`) and `captain`. Every registered skill belongs to at least one role unless it sets `"unshipped": true`, and a shared skill goes in each role that reads it.

agent-kernel builds each lane's plugin dir from its role's list. It reads only the skills' `name` and `plugin` and the roles' `skills`, and ignores the rest. It ignores a role it has no use for. It picks the skill each lane starts with from its own [start map](https://github.com/venkatsowrirajan/agent-kernel/blob/main/internal/skills/entry.go), not from the registry.

## Schema

`schema` is 1 today. It goes up when a change to `roles` or a skill entry would make an older kernel build the wrong plugin dir, such as a renamed field or a new meaning for an existing one. Adding a role, a skill or an optional field doesn't bump it. The kernel doesn't read `schema` today, so the number records the contract for people and skillcheck. A registry with no `roles` is a legacy pack that the kernel loads by plugin, but skillcheck requires both `schema` and `roles` in this repo.
