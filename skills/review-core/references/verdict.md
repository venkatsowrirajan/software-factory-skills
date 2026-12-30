# Review verdict, schemas 1 and 2

Every committed-scope review ends in one typed verdict, the same one in each mode. In a kernel
review lane it is the payload of the kernel's terminal `approve` or `request_changes` tool, which
the kernel stores as `approve` or `changes` against the head it checked out. Everywhere else, and in
a kernel lane's report too, it is one fenced block at the end of the human-readable report, and in
review-pr just before the review log entry. The block is data, not prose, and the voice pass keeps
it exact.

The block's opening line is exactly ```` ```json review-verdict ```` and its closing line is exactly
three backticks. It holds one JSON object. A report holds exactly one such block. It holds no other
`json review-verdict` block and no other quoted JSON whose top-level object has a `schema` key, such
as a copy of this example, registry.json or a JSON Schema file. Describe such files in prose or
quote them without that key.

The verdict is schema 1 by default. It is schema 2 only on a re-review whose brief lists prior
finding ids, and then it is schema 1 plus `prior`, the status of each of those ids. A brief that
lists no prior ids, as on a first review, gets schema 1 with no `prior` key. agent-kernel's parser
accepts schema 1 only until it reads schema 2, and until then its briefs list no prior ids, so this
rule keeps every verdict it gets at schema 1. The example is a schema 2 re-review. Its schema 1 form
drops `prior` and says `"schema": 1`.

```json review-verdict
{
  "schema": 2,
  "head_sha": "3f9c2ab0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6",
  "base_sha": "8e1d0c2b3a4f5e6d7c8b9a0f1e2d3c4b5a6f7e8d",
  "verdict": "request_changes",
  "intent": "stated",
  "risk": {
    "level": "medium",
    "reason": "The retry loop changes error handling on every client call."
  },
  "findings": [
    {
      "severity": "blocking",
      "where": "internal/client/retry.go:42",
      "text": "The retry path drops the first error, so callers see success. Return it.",
      "confidence": 95
    },
    {
      "severity": "should_fix",
      "where": "internal/client/retry_test.go",
      "text": "No test covers a retry that fails every time. Add one that checks the error.",
      "confidence": 85
    },
    {
      "severity": "ask_user",
      "where": "internal/client/retry.go:12",
      "text": "The task caps retries at 3 on purpose, but the API allows 5. Keep 3?",
      "confidence": 80
    },
    {
      "severity": "nit",
      "where": "internal/client/retry.go:30",
      "text": "The name n hides that it counts attempts. Call it attempts.",
      "confidence": 90
    }
  ],
  "coverage": {
    "reviewed": ["internal/client/retry.go", "internal/client/retry_test.go"],
    "unreviewed": []
  },
  "prior": [
    {"id": "f1", "status": "fixed"},
    {"id": "f2", "status": "open"},
    {"id": "f3", "status": "withdrawn"}
  ]
}
```

## Fields

All fields are required, with these exact lowercase names, except that only schema 2 has `prior`.
Add no others, at any level: the kernel refuses an unknown key, and a change to the fields bumps
`schema`. In a kernel review lane, the `approve` tool takes only a `summary` and `request_changes`
takes only `findings`, as a list or as one text, as review's SKILL.md maps them. Neither takes
`prior`, which goes only in the block.

- `schema`: the number `1`, or `2` exactly when the brief lists prior finding ids.
- `head_sha`: the full 40-character lowercase `HEAD_SHA` that was reviewed, the PR head, never a
  branch name or short SHA. In a kernel lane it must equal the head the kernel checked out, or the
  kernel refuses it.
- `base_sha`: the full 40-character lowercase `BASE_SHA` the review pinned as its base, the same
  commit as the summary's `base:` line.
- `verdict`: `approve` or `request_changes`.
- `intent`: `stated` when the PR description or task states the intent, from review-intent, and
  `missing` when it doesn't.
- `risk`: review-intent's risk, an object with `level`, one of `low`, `medium` or `high`, and
  `reason`, its one-line reason, never blank.
- `findings`: every finding reported at this head, `[]` for none, never left out. Each has:
  - `severity`: `blocking`, `should_fix`, `nit` or `ask_user`.
  - `where`: `path:line` for a validated review-core anchor on the reviewed head, or `path` alone
    for a finding with no head line, such as a missing ask, a deleted line or a whole-file issue.
    Use the changed path the finding is about, or the path the missing work belongs in. Use `.`
    only for a limitation that concerns no single path.
  - `text`: what is wrong and the fix. An `ask_user` finding asks the question. A limitation
    finding starts with `limitation: ` and says what wasn't covered.
  - `confidence`: the finding's whole-number confidence from review-core, 80 to 100. A limitation
    finding is a fact about the review, so it takes `100`.
- `coverage`: review-intent's coverage record, an object with two lists of changed paths,
  `reviewed`, the paths the review read, and `unreviewed`, the ones it didn't. Each list may be
  empty but is never left out, and no entry is blank.
- `prior`: schema 2 only. One entry for every prior finding id the brief lists, in the brief's
  order. Report each listed id exactly once, and never invent one: an id the brief doesn't list
  makes the kernel refuse the verdict. Each entry has:
  - `id`: the id exactly as the brief gives it.
  - `status`: `fixed` when code on this head proves the fix, `open` when the finding still stands,
    and `withdrawn` when evidence shows the finding was wrong. An `open` finding is also in
    `findings` at its current severity, except in a skip verdict. A `fixed` or `withdrawn` one
    isn't.

## Mapping and verdict

Core severities are already `blocking`, `should_fix` and `nit`, so findings keep them unchanged.
The wrapper decides which findings it reports, and its own rules say how pre-existing ones enter.
Two kinds of finding aren't for the author to fix:

- **Ask-user:** a review-intent finding that challenges a deliberate choice in the intent. Its
  `severity` is `ask_user`. The user answers it, not the author.
- **Limitation:** anything that keeps the review from finishing clean, such as an unreviewed path,
  missing evidence or a skip. It is a `should_fix` whose `text` starts with `limitation: `, one per
  unreviewed path, with that path as `where`.

`verdict` is `request_changes` exactly when there is a `blocking`, `should_fix` or `ask_user`
finding, and `approve` otherwise. `approve` may carry nits only. Nits alone don't stop `approve`. So
an open ask-user finding, an unreviewed path or a limitation forces `request_changes`, and the
kernel refuses an `approve` that carries one or that lists an `unreviewed` path. An `approve` also
needs at least one `reviewed` path. Neither marked kind reaches the author as a required fix:
review's SKILL.md keeps them out of the kernel's required fixes in each tool form.

Missing intent doesn't stop `approve` while review-intent's missing-intent mode is `shadow`, as it
is today. In `blocking` mode it becomes a limitation finding.

A skipped review, from review-core's should-review gate or a closed or merged PR, still ends in a
verdict: `request_changes` with one limitation finding, `limitation: skipped: ` and the skip reason,
at the first changed path or `.`, with `confidence` `100`. That one finding stands in for the
per-path limitation findings. Its `coverage` lists every changed path
as `unreviewed`. Its `intent` is `stated` when the PR description or task states the intent, and
`missing` otherwise. Its `risk` level is `medium`, as for any unreviewed path, and its reason starts
with `skipped: ` and the skip reason. On a schema 2 brief, its `prior` marks every listed id
`open`, since nothing was checked, and they stay out of its `findings`. A skip is never a
clean approval.

Uncommitted scope has no commit that holds what was reviewed, so it has no verdict. The report says
the review was uncommitted and has no verdict block.

## Verdict summary

The report, and in a kernel lane the `approve` tool's `summary`, opens its verdict part with these
five lines. The kernel quotes the summary to the user and never parses it.

```text
base: <BASE_SHA>
intent: stated
risk: <low|medium|high>: <one-line reason>
reviewed: <paths, comma-separated, or none>
unreviewed: <paths, comma-separated, or none>
```

`intent` is `stated`, or `missing (shadow)` with no stated intent, from review-intent. The block's
`intent` is then `missing`. `risk` and the two path lists are review-intent's risk level and
coverage record, the same as the block's `risk` and `coverage`. Together the lists hold every
changed path exactly once. Take them from `git diff -z --name-only`, so names aren't quoted, list a
rename under its new path, and drop duplicates. A skip says `skipped` in the risk reason.

## Checks before emitting

Check that `head_sha` and `base_sha` are 40 lowercase hex characters, `head_sha` equals
`git rev-parse HEAD` in the checkout and the head the caller pinned, `base_sha` equals the pinned
`BASE_SHA`, every `path:line` passed review-core's anchor check, every confidence is 80 to 100, the
verdict matches the findings by the rule above, a schema 2 block's `prior` lists every id the
brief lists exactly once and no other, and the block's `coverage` and the two summary path
lists together match the deduped output of `git diff -z --name-only "$MERGE_BASE" "$HEAD_SHA"`
exactly.

One exception: a standalone review-pr session that stops on a closed or merged PR has no checkout.
Its skip verdict takes `head_sha`, `base_sha` and the changed paths from the PR snapshot, and skips
the checkout and diff checks. The SHA format check still applies.
