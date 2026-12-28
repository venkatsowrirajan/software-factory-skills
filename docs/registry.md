# The registry

[`registry.json`](../registry.json) lists every skill in the pack, one entry per skill, plus a `schema` version and a `roles` map. Skillcheck (`go run ./tools/skillcheck`) holds the repo to it. [What skillcheck checks](#what-skillcheck-checks) sums up its rules, and [AGENTS.md](../AGENTS.md) says how to work within them.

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

## Skill graph

The graph says which skills may run after which, as data skillcheck can check. [The skill graph by use case](skill-graph.md) draws it for each kind of work. Each move is keyed by an outcome, the word for how the skill ended, and the graph picks the next skill from it. Six optional fields on a skill entry carry it:

- `entry` marks a skill a flow may start at, and its `on` lists the triggers that start it. Each trigger starts exactly one entry: `feature_request` (`clarify`), `idea` (`grill-me`), `requirements` (`plan`), `multi_pr_plan` (`to-tickets`), `clear_change` (`implement`), `cleanup` (`simplify`), `bug` (`diagnostic-reasoning`), `question` (`investigate`), `main_ci_failure` for a flaky test or red CI on the main branch (`diagnosing-bugs`), `pr_ci_failure`, `pr_conflict` and `pr_review_comments` for a follow round on a delivered PR (`pr-fix`), `pr_review` (`review-pr`) and `voice_profile` (`build-write-like-me`).
- `calls` lists the skills this one runs inside its own session, in the order its text names them. Each one returns to the caller. It means "may call", not "always calls": `implement` runs `diagnosing-bugs` only when a bug fix needs the sibling sweep. Every skill that writes prose lists `write-like-me`.
- `outcomes` lists the words the skill can end on. It must equal the set of `on` words in the skill's `next`, counting a move with no `on` as `done`, so a skill with `next` always lists its outcomes and a skill without `next` lists none. The words are `done` (the work is finished), `approve` and `changes` (a review's verdict), `split` (the work spans more than one PR), `fail`, `ask_user` (the user has to decide), `gap` (an upstream artifact is missing something, so go back to the skill that makes it) and `open` (a design decision is the user's to make before the work can go on).
- `next` lists the moves after the skill ends, in a new run, lane or captain step. Each move is `{"to", "on", "when", "guard", "default", "loop", "carries"}`. `to` is a registered skill, `end` when the work is done, or `user` when the decision goes back to the user. `on` is one of the skill's `outcomes`, and `done` when it's left out. `when` is the lane's state, `delivered` once a PR is open or `undelivered` before that, and a move with no `when` holds in both. `guard` is `user` on a move the captain makes only with the user's yes, and a guarded move is never a default. When an outcome has more than one move, exactly one unguarded move sets `"default": true` for each `when` value, so the captain always knows where to go without asking. `carries` is optional and only for display: `requirements`, `plan`, `tickets`, `diff`, `verdict` or `report`. `loop: true` marks a move that repeats, whose target can lead back to its source through `next`, and counts against the top-level `graph.limit`. A loop move may override that with its own `limit` and `on_limit`.
- `lenses` lists optional passes a skill runs from its own files, each `{"name", "ref", "when"}`. `ref` is a path inside the skill's dir. `when` is `requested`: the lens runs only when the brief asks for it.
- `utility: true` marks a skill any skill may use, outside the flow, like `write-like-me`. A utility sets none of `entry`, `calls`, `next` or `lenses`.

A skill with no `next` and no `utility` is reached through someone's `calls`, like `validate`, `review-core` and `review-intent`, and goes back to its caller. So a `next` move goes to `end`, `user` or a skill with `next` of its own, never to a called skill, where the flow would have nowhere to go.

The top-level `graph` block is `{"version": 1, "limit": 4, "on_limit": "ask_user"}`. `version` is the graph's own contract number, apart from `schema`, and goes up when a field changes meaning. `limit` is one default cap for every move marked `loop: true`, and it matches agent-kernel's `review_rounds` default. Only a loop move counts as a round. Other moves can also lead back to their source through `next`, such as `implement` to `review` or `plan` to `implement`, but they run once per pass and aren't capped. Fan-out isn't a round either: `to-tickets` to `implement` runs once per ticket. These are the loop moves today, and a skillcheck test keeps this list in step with `registry.json`:

- `review` to `implement` on `changes` when `undelivered`, before the PR is open
- `review` to `pr-fix` on `changes` when `delivered`, once it is

`review`'s `changes` move to `plan` is guarded, so the captain takes it only when the user says the plan itself was wrong. Every move that would start a code change from a skill that doesn't own one is guarded too. `diagnostic-reasoning` hands its report to `user` by default, and goes on to `implement` or `plan` only with the user's yes, since its diagnosis isn't permission to change code. `investigate` goes to `clarify`, `plan` or `implement` only when the user asks for it. `grill-me` goes back to `clarify` on `gap` only with the user's yes as well. `clarify` has no move straight to `implement`: a change that's already clear starts there through the `clear_change` trigger. After four rounds of a loop move, the captain asks the user to ship anyway, run more rounds, or fail the work. The only `on_limit` today is `ask_user`, and no move overrides the default. agent-kernel still uses its own `review_rounds` setting today, and reading the limit from here is a kernel follow-up. `review-core`'s `simplification` lens is how the captain gets simplification ideas on someone else's PR, as nits. It calls `simplify` in suggest-only mode, which lists changes without editing or committing, so the `review` role carries `simplify` and the `validate` skill it calls.

The skill text and the graph have to agree. Every skill with `next` has a `## Outcomes` section in its `SKILL.md`, with one `- word: condition` item for each of its `outcomes`, and no other words. The text says how the skill ended, and the graph picks what runs next, so the text never hands off to another skill. A sentence in a `SKILL.md` or its description that names a registered skill in backticks next to a handoff verb (hand, feed, invoke, run, start, route or then, in any form) has to name the skill itself or one in its `calls`. A sentence that names one without such a verb is fine, like "copies `clarify`'s artifact". Skill text doesn't count rounds either: `graph.limit` owns the cap, so a number of two or more next to round, cycle or pass is rejected, also with one word between them or a hyphen or slash join, like "three disagreement cycles" or "3-round". "One round" is a unit of work, not a cap, so it passes.

The graph holds skill outcomes, not lane policy. It doesn't name lane kinds, models or repo settings such as whether a repo runs a review. agent-kernel maps its own events onto the outcome and trigger words and still picks the skill each lane starts with. Nothing enforces the graph: the kernel never refuses a move that isn't in it. The captain asks the user before making one, and a move the user keeps approving means the graph is missing that edge, so add it here.

## Schema

`schema` is 1 today. It goes up when a change to `roles` or a skill entry would make an older kernel build the wrong plugin dir, such as a renamed field or a new meaning for an existing one. Adding a role, a skill or an optional field doesn't bump it. The kernel doesn't read `schema` today, so the number records the contract for people and skillcheck. A registry with no `roles` is a legacy pack that the kernel loads by plugin, but skillcheck requires both `schema` and `roles` in this repo.

## What skillcheck checks

[`tools/skillcheck/check.go`](../tools/skillcheck/check.go) is the source of truth. In short, skillcheck rejects:

- plugin metadata that doesn't match `.claude-plugin/marketplace.json`, a plugin with no version, or plugins whose versions differ
- a missing or unknown registry `schema`, a registry with no `roles`, and duplicate keys in `registry.json` (including keys that differ only by case)
- a skill on disk with no registry entry, an entry with no skill, a skill name in two entries, two skills with one job, a bad `load` mode, a `source` that isn't `null`, and a `modified` field
- a forked skill without exactly one well-formed `NOTICE` credit, and a credited license whose text `NOTICE` doesn't carry
- role problems: a role with no skills, a skill listed twice, an unregistered or unshipped skill in a role, a registered skill in no role, role names that differ only by case, and a prose-writing skill in a role without `write-like-me`
- a `../` reference that leaves the skills dir or names a skill outside the role
- graph problems: a `calls` or `next` name that isn't registered, a skill that calls itself or calls one skill twice, a prose-writing skill whose `calls` lacks `write-like-me`, an entry with no trigger, an unknown trigger or one that starts two entries, a skill entry or move with an unknown field, a move with an unknown outcome or artifact, an unknown or repeated word in `outcomes`, `outcomes` that differ from the set of `on` words in `next`, a missing `graph` block, or one with no `version`, an unknown `version` or field, a `limit` below 1 or an unknown `on_limit`, a move with an unknown `when` or `guard`, a guarded default, `loop` on a move that never repeats (a move to `end` or `user` never does), a move `limit` below 1 or with an unknown `on_limit`, a `limit` or `on_limit` on a move without `loop`, a lens with an unknown `when` or a `ref` that's missing or outside its skill, a move listed twice, a move into a skill with no `next` of its own, two defaults for one outcome and `when`, none among several moves, or defaults that leave a `when` value uncovered, a skill with `next` and no path to `end` or `user`, a called skill missing from a role that carries its caller, a utility that also sets `entry`, `calls`, `next` or `lenses`, and a shipped skill that isn't an entry or a utility and can't be reached from an entry through `calls` and `next`
- skill text problems: a skill with `outcomes` whose `SKILL.md` has no level-two `## Outcomes` section or no list in it, an item that isn't an outcome word, a colon and its condition, a word listed twice, missing from the section or not in `outcomes`, the section on a skill with no `outcomes`, a handoff sentence that names a registered skill outside `calls`, and a round count
- a mirror that differs from its canonical copy in any file
- a `SKILL.md` whose frontmatter name, description or invocation flags don't match its registry entry
- a prose-writing skill that never invokes `write-like-me` by bare name, a direct reference to the voice rules or profile outside `write-like-me`, a plugin-qualified skill name, and a personal home path
- delivery commands in either lane plugin (`git push`, `git worktree`, or gh's `pr`, `api` or `repo` commands)
- a relative link in a `SKILL.md` or `references/*.md` whose target doesn't exist
