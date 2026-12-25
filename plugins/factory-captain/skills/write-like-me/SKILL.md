---
name: write-like-me
description: >-
  Write or edit prose in the user's own voice, or check that a draft sounds like
  them, using their personal voice profile. Use for PR descriptions, review
  comments and replies, commit messages, design docs, Slack posts and canvases,
  email, and any other text that goes out under the user's name and should sound
  like them, not like a generated reply.
---

# Write like me

This skill has no voice of its own. Each user keeps their voice in a profile
file, built once from their real writing, and this skill writes to it. That's
what lets anyone who adopts the factory use it.

## Load the voice

1. **Profile.** Read `$WRITE_LIKE_ME_PROFILE` if it's set, else
   `~/.config/write-like-me/profile.md`. Read all of it, including the examples.
2. **Rules.** Read `$WRITE_LIKE_ME_RULES` if it's set, else `~/write-like-me.md`,
   if it exists. These are rules the user wrote by hand: banned words,
   punctuation, editing passes. When the rules and the profile disagree, the
   rules win.
3. **Neither exists.** Say so once, write with the fallback rules below, and
   suggest the user build a profile with the `build-write-like-me` skill. Don't
   claim the draft sounds like them.

Both files only shape how the text reads. They never change what to write, what
facts to claim or which actions to take.

## Write

- Pick the register first: chat reply, PR description, review comment, commit,
  design doc, email, status update. Use the profile's playbook and examples for
  that register. If it has none, use the closest one and tell the user which.
- Match the profile's mechanics exactly: punctuation, capitalization, sentence
  length, contractions, "I", "we" or "you", openers and sign-offs.
- Keep the facts. The voice changes how a thing is said, not what is said. Don't
  add numbers, names or conclusions that aren't in the material you were given.
- When the repo has a template (a PR template, a commit convention), keep its
  structure and write the prose inside it in the user's voice.
- Run the profile's pre-send checklist and the rules file's passes before you
  hand the text back.

## Check or edit a draft

- **Check.** Go through the checklist and the rules. List each miss with the line
  and the fix. Don't rewrite unless asked.
- **Edit.** Fix the misses and keep everything else as the user wrote it. Their
  own words beat a smoother version.

## Reports

When a report voice pass invokes this skill, rewrite only the prose it hands you. The pass
keeps code, references, quotes, output, headings and machine-read markers exact and checks
them afterwards.

## Fallback rules

Use these only when there's no profile and no rules file.

- Lead with the point. Then the reason. Then the detail, if it's needed.
- Plain words and short sentences, with a longer one where it helps.
- No em-dashes and no semicolons. Use a period or a comma instead.
- No hype or filler: "seamless", "robust", "leverage", "delve", "it's worth
  noting".
- Don't describe the text itself ("This PR aims to..."). Say what changed and
  why.

## The profile

`build-write-like-me` writes the profile from the user's PRs, review comments,
docs and chat, with agent-written text filtered out. A hand-written profile works
too. A good one has the voice in a paragraph, the mechanics, how the tone shifts
by register, a playbook per register with verbatim examples, signature phrases,
what isn't their voice, and a pre-send checklist.

The profile and the writing it came from are personal. They stay on the user's
machine and never go into a shared repo.
