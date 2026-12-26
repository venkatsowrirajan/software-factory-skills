---
name: validation-supervision
description: Load when a change already has an active no-mistakes validation run, including a mid-run requirement change or finding, and before deciding or answering any ask-user finding.
user-invocable: false
metadata:
  internal: true
---

# Validation supervision

Whoever starts a no-mistakes run owns it. That session makes every `no-mistakes axi run` and `no-mistakes axi respond` call through the next gate or outcome. Nobody else answers its gates.

Once validation starts, route new requirements to follow-up work rather than expanding the current change, unless a new requirement completely invalidates the work being validated. The smallest downstream changes needed to keep already accepted behavior correct, add behavioral tests where an executable contract exists, or keep documentation accurate stay within the current change, even when they touch files nobody named at the start. Corrections required to meet already accepted intent are not new requirements.

Only a current, explicit instruction that completely invalidates the work being validated keeps the work with the same owner instead of routing it to follow-up work. That owner cancels the active run with no-mistakes axi's supported abort command and confirms through axi status that the run has stopped before changing any code. Then it follows `branch_sync.next_action` from structured axi status. Use axi sync's supported guarded recovery only when its code is `recover_custody`, and otherwise proceed only when structured status confirms that branch ownership is already returned and no recovery is needed.

Custody recovery settles branch ownership, not content. The owner replaces the obsolete work from the correct pre-invalidation base rather than building on top of the recovered but obsolete head, and keeps the obsolete run's own pipeline-fix commits out of what gets validated and shipped. Apart from that single supported abort, don't hand-edit, commit, restart, or start a second validation run while the obsolete run still owns the branch. Once ownership is settled, validate exactly once against that final head, so no obsolete or intermediate head is ever treated as authoritative.

A reviewer's question shows in `no-mistakes axi status` as a `question-<id>` finding on the review gate, with the options the reviewer stated. Decide it if it's within the accepted intent, and otherwise ask the user. Answer with `no-mistakes axi answer --question question-<id> --answer <option>`, using one of the stated options wherever you can. An approval gate takes `no-mistakes axi respond --action approve|fix|skip|abort`. With `--action fix`, every finding the gate shows goes in `--findings` or `--ignore`, and fix guidance goes in `--instructions-file`. `--action abort` needs `--reason`. Never pass `--yes`, and keep processing every blocking return until the outcome or a genuinely new question.

Judge validation by the run's resolved outcome from axi status, never by shell liveness, the last status event, or a raw run record. A run parked at approval or fix-review follows the active gate help. Hand-editing, committing, aborting, or restarting during an active run duplicates pipeline ownership outside the sequence above, so go back to the gate response flow instead. Report the PR when CI first turns green rather than waiting for merge monitoring to finish.

Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of every validation report to the user. Gate names, finding and question IDs, axi commands, status output and the PR URL stay exact.
