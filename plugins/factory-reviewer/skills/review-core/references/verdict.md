# Review verdict, schema 1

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

```json review-verdict
{
  "schema": 1,
  "verdict": "request_changes",
  "reviewed_head": "3f9c2ab0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6",
  "findings": [
    {
      "severity": "blocking",
      "where": "internal/client/retry.go:42",
      "text": "The retry path drops the first error, so callers see success. Return it."
    },
    {
      "severity": "should_fix",
      "where": "internal/client/retry_test.go",
      "text": "No test covers a retry that fails every time. Add one that checks the error."
    },
    {
      "severity": "should_fix",
      "where": "internal/client/retry.go:12",
      "text": "ask_user: The task caps retries at 3 on purpose, but the API allows 5. Keep 3?"
    },
    {
      "severity": "nit",
      "where": "internal/client/retry.go:30",
      "text": "The name n hides that it counts attempts. Call it attempts."
    }
  ]
}
```

## Fields

All fields are required. Add no others: a change to the fields bumps `schema`. The kernel's tools
take the same fields without `schema`, plus a `summary`.

- `schema`: the number `1`.
- `verdict`: `approve` or `request_changes`, the kernel tool it goes through.
- `reviewed_head`: the full 40-character `HEAD_SHA` that was reviewed, never a branch name or short
  SHA. In a kernel lane it must equal the head the kernel checked out, or the kernel refuses it.
- `findings`: every finding reported at this head, possibly empty. Each has:
  - `severity`: `blocking`, `should_fix` or `nit`.
  - `where`: `path:line` for a validated review-core anchor on the reviewed head, or `path` alone
    for a finding with no head line, such as a missing ask, a deleted line or a whole-file issue.
    Use the changed path the finding is about, or the path the missing work belongs in. Use `.`
    only for a limitation that concerns no single path.
  - `text`: what is wrong and the fix. An ask-user finding starts with `ask_user: ` and asks the
    question. A limitation finding starts with `limitation: ` and says what wasn't covered.

## Mapping and verdict

Core severity maps as Critical to `blocking`, Important to `should_fix` and Suggestion to `nit`.
The wrapper decides which findings it reports, and its own rules say how pre-existing ones enter.
Two kinds of `should_fix` finding aren't for the author to fix:

- **Ask-user:** a review-intent finding that challenges a deliberate choice in the intent. It is a
  `should_fix` whose `text` starts with `ask_user: `. The user answers it, not the author.
- **Limitation:** anything that keeps the review from finishing clean, such as an unreviewed path,
  missing evidence or a skip. It is a `should_fix` whose `text` starts with `limitation: `, one per
  unreviewed path, with that path as `where`.

`verdict` is `request_changes` exactly when there is a `blocking` or `should_fix` finding, and
`approve` otherwise. `approve` may carry nits only. Nits alone don't stop `approve`. So an open
ask-user finding, an unreviewed path or a limitation forces `request_changes`. The kernel sends only
`blocking` findings back to the author, so neither marked kind reaches the author as a fix.

Missing intent doesn't stop `approve` while review-intent's missing-intent mode is `shadow`, as it
is today. In `blocking` mode it becomes a limitation finding.

A skipped review, from review-core's should-review gate or a closed or merged PR, still ends in a
verdict: `request_changes` with one limitation finding, `limitation: skipped: ` and the skip reason,
at the first changed path or `.`. A skip is never a clean approval.

Uncommitted scope has no commit that holds what was reviewed, so it has no verdict. The report says
the review was uncommitted and has no verdict block.

## Verdict summary

The report, and in a kernel lane the tool's `summary`, opens its verdict part with these five
lines. The kernel quotes the summary to the user and never parses it.

```text
base: <BASE_SHA>
intent: stated
risk: <low|medium|high>: <one-line reason>
reviewed: <paths, comma-separated, or none>
unreviewed: <paths, comma-separated, or none>
```

`intent` is `stated`, or `missing (shadow)` with no stated intent, from review-intent. `risk` and
the two path lists are review-intent's risk level and coverage record. Together the lists hold every
changed path exactly once. Take them from `git diff -z --name-only`, so names aren't quoted, list a
rename under its new path, and drop duplicates. A skip says `skipped` in the risk reason. Keep each
finding's confidence in the report, not the verdict.

## Checks before emitting

Check that `reviewed_head` is 40 lowercase hex characters and equals `git rev-parse HEAD` in the
checkout and the head the caller pinned, every `path:line` passed review-core's anchor check, the
verdict matches the findings by the rule above, and the two summary path lists together match the
deduped output of `git diff -z --name-only "$MERGE_BASE" "$HEAD_SHA"` exactly.

One exception: a standalone review-pr session that stops on a closed or merged PR has no checkout.
Its skip verdict takes `reviewed_head`, the base and the changed paths from the PR snapshot, and
skips the checkout and diff checks. The SHA format check still applies.
