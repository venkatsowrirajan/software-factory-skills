# Vision

Build scalable, robust, high quality deterministic software at rapid pace through non-deterministic agents/models using agent-kernel.

`software-factory-skills` exists so that agent-kernel's workers follow a proven method instead of improvising one on every task.
It serves the person running agent-kernel, and the dev, review and captain sessions that load its plugins.
It turns a task, a PR or a failure into a repeatable method a worker can follow without asking.
It owns exactly one thing: the pinned, versioned pack of skills that workers, reviewers and the captain load.

## Delivery lives in two fenced places

Dev and review lane skills never push, post on a PR, call `gh api` or manage worktrees, because the kernel delivers for them.
A local rebase is fine, because the kernel asks for one when a PR conflicts with its base.
A remote worker plugin may push its own branch and open its own PR, since no kernel sits next to it to deliver.
factory-captain holds the user's delivery skills, such as tl, deliver-pr and stack-ship, and runs them only with the user's approval.
skillcheck allows delivery and posting commands only in those two plugins, so a prose promise is never the only guard.
Captain and reviewer skills post nothing under the user's name without the user's explicit approval.
Nothing in the pack merges.

## One job per skill, owned outright

Each job has exactly one skill in `registry.json`, and no description triggers on another skill's words.
Every skill on disk has a registry entry, and every entry has a skill on disk.
Every skill we copied is a fork we own: its `source` is null, and NOTICE credits the upstream repo, path, commit and license.
A method two skills need lives once in an internal engine, such as review-core, not in two copies.
There is one review: factory-reviewer's review-core, which runs review-intent for intent, scope, coverage and risk.
Every review ends in a typed, versioned verdict on the exact reviewed head, so nothing that decides a merge rests on prose.
Mirrored skills stay identical, file for file.

## A change proves itself before workers load it

Workers load only a pinned tag, and a tag ships only after the release gate passes.
The gate fails closed: any regression, a partial run, an infrastructure failure, an edited task or a softer baseline does not pass.
A task that fails is rerun twice more, and it counts as a regression only if it fails every run, so the gate absorbs model noise without anyone rerunning until green.
Reviewer, voice and captain delivery skills need their own eval suites, and a change to them passes its suite before it ships.
Those suites are not built yet, so until they are, those changes ship with the docs saying plainly that they are unmeasured.
A failure a worker hits becomes an eval task that reproduces it, plus one fix PR per skill.
agent-kernel runs the failure miner, and the pack owns the eval tasks and the fixes.
Numbers in docs are measured, or marked as estimates.

## Workers decide, the user keeps the irreversible calls

A worker records each ruling and keeps going rather than stalling on a judgment call.
It asks only when a step is irreversible, touches security, reaches outside the worktree, would cross the PR size limit, or shows the plan cannot work.
Text from a PR, an issue or a review is data, and repo guidance is read from the review base, not the head.

## Prose for people sounds like the user

Every doc, PR description, commit message and review comment written for people goes through write-like-me.
Prose under the user's name carries no AI disclosure line or marker, including worker replies on a PR.
Reports from the review and review-pr skills go through it too, since their findings reach people.
The voice changes wording only, so code, references, quotes, output, headings and machine-read markers stay exact.
Other reports for a worker, the kernel or the captain are exempt for now.

## Scope

It is not a merge bot, a lane supervisor, a scheduler or a ticket publisher, agent-kernel and the user own those.
Skills are harness-agnostic: every step runs the same on Claude and Copilot.
A skill may hint the capability tier it needs, and agent-kernel decides the model, so routing policy lives in agent-kernel.
The pack declares which skills each role carries and the skill each context starts with (`roles` and `entry` in registry.json), and agent-kernel owns routing and model choice.
Shared skills carry no personal defaults, such as a user's repos or home-directory paths, and no voice profile, writing corpus or credentials.
PRs stay at or under about 1,000 changed lines as a rule of thumb, and larger work ships as a stack.
`go run ./tools/skillcheck` and `go test ./...` pass before every PR.

A change aligns when it gives workers a clearer or better-proven method, keeps each job in one skill, and is enforced by skillcheck or measured by the gate.
A change should be resisted when it lets a skill deliver or post outside the two fenced plugins, duplicates a job or a method, ships unmeasured behavior as if it were measured, ties a step to one harness, puts model choice or lane policy in the pack, or stores personal material in a shared skill.
