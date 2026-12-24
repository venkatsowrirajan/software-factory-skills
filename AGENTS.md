# Agent instructions

Read [VISION.md](VISION.md) before you start. It says what software-factory-skills is for. Check your change against it.

# Working in this repo

- One skill per job. A new skill can't claim a job another skill in `registry.json` owns, and its description can't trigger on another skill's words.
- Worker skills never deliver. No `git push`, `gh pr`, `gh api`, `gh repo` or `git worktree`. The kernel pushes, posts on the PR and follows it until it merges. A local rebase is fine, since the kernel asks for one when the PR conflicts with its base.
- Every skill on disk has a `registry.json` entry, and every entry has a skill on disk. Every skill we copied is a fork we own. Its `source` is `null` and it sets `"forked": true`. `NOTICE` keeps the upstream copyright notice, the full license text and exactly one `Skill` credit line per fork with the repo, path, commit and license it was copied from, under that repo's heading. We do not track upstream drift. Skillcheck requires a null `source` on every entry, rejects `modified`, and checks that every forked skill has exactly one well-formed credit whose repo matches its heading and whose license text is in `NOTICE`.
- Dev lanes load `factory-worker`. Report and review lanes will load `factory-reviewer` from the same pin once the separate agent-kernel change supports it. Captain sessions install `factory-captain` and `factory-reviewer` together.
- `write-like-me` is canonical in `factory-reviewer`, with registry-declared mirrors in `factory-worker` and `factory-captain`. Keep the copies identical. Skillcheck checks every file in them.
- Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `"writes_prose": true` in the registry and invoke `write-like-me` using its catalog name, in `SKILL.md` or a reference it loads. Skillcheck enforces this. With both captain and reviewer plugins loaded, use `factory-reviewer:write-like-me`. Reports for a worker, the kernel or the captain are exempt. Only the voice skill reads the user's rules file directly. The profile builder may write and check its profile output.
- A skill that should only run when typed has `disable-model-invocation: true` in its frontmatter and `"load": "typed"` in the registry.
- A shared engine uses `"load": "internal"`, `disable-model-invocation: true` and `user-invocable: false`. Audience skills read its method instead of exposing another user-facing job.
- PR size: Keep each PR at or under about 1,000 changed lines including tests, so a reviewer can take in the high level quickly. Split larger work into a stack of small PRs that each review on their own. `plan` and `to-tickets` size slices to fit, and `implement` stops to propose a split before crossing it.
- Run `go run ./tools/skillcheck` and `go test ./...` before you open a PR.
- Use `write-like-me` for authored prose. Docs follow `~/write-like-me.md` when it's available: no em-dashes, no semicolons.
