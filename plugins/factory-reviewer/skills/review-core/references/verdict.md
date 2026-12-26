# Review verdict, schema 1

Every committed-scope `review` and `review-pr` report ends in one typed verdict block. It sits
after the human-readable report, and in review-pr just before the review log entry. A tool stores it
against the reviewed head, so the block is data, not prose, and the voice pass keeps it exact.

The block is a fenced block whose opening line is exactly ```` ```json review-verdict ```` and whose
closing line is exactly three backticks. It holds one JSON object. A report holds exactly one such
block. It holds no other `json review-verdict` block and no other quoted JSON whose top-level object
has a `schema` key, such as a copy of this example, registry.json or a JSON Schema file. Describe
such files in prose or quote them without that key.

```json review-verdict
{
  "schema": 1,
  "head_sha": "3f9c2ab0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6",
  "base_sha": "9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b",
  "verdict": "request_changes",
  "intent": "stated",
  "risk": {"level": "high", "reason": "An open blocking finding drops errors in the shared client."},
  "findings": [
    {
      "severity": "blocking",
      "where": "internal/client/retry.go:42",
      "text": "The retry path drops the first error, so callers see success. Return it.",
      "confidence": 90
    },
    {
      "severity": "should_fix",
      "where": "internal/client/retry_test.go",
      "text": "No test covers a retry that fails every time. Add one that checks the error.",
      "confidence": 85
    },
    {
      "severity": "nit",
      "where": "internal/client/retry.go:30",
      "text": "The name n hides that it counts attempts. Call it attempts.",
      "confidence": 80
    },
    {
      "severity": "ask_user",
      "where": "internal/client/retry.go:12",
      "text": "The task caps retries at 3 on purpose, but the API allows 5. Keep 3?",
      "confidence": 85
    }
  ],
  "coverage": {
    "reviewed": ["internal/client/retry.go", "internal/client/retry_test.go"],
    "unreviewed": []
  }
}
```

## Fields

All fields are required. Add no others: a change to the fields bumps `schema`.

- `schema`: the number `1`.
- `head_sha`: the full 40-character `HEAD_SHA` that was reviewed, never a branch name or short SHA.
- `base_sha`: the full 40-character `BASE_SHA` the review compared against.
- `verdict`: `approve` or `request_changes`.
- `intent`: `stated` or `missing`, from review-intent, which says whether the review had a stated
  intent to judge the change against.
- `risk`: `level` is `low`, `medium` or `high`, and `reason` is one line, from review-intent.
- `findings`: every finding reported at this head, possibly empty. Each has:
  - `severity`: `blocking`, `should_fix`, `nit` or `ask_user`.
  - `where`: `path:line` for a validated review-core anchor on the reviewed head, or `path` alone
    for a finding with no head line, such as a missing ask, a deleted line or a whole-file issue.
    Use the changed path the finding is about, or the path the missing work belongs in.
  - `text`: what is wrong and the fix, or for `ask_user` the question.
  - `confidence`: a JSON integer from 80 to 100 with no decimal point, review-core's score. An
    item review-core didn't score this round, such as an earlier open item or a pre-existing nit,
    carries the last score it was given.
- `coverage`: `reviewed` and `unreviewed`, review-intent's lists of changed paths. Together they
  hold every changed path exactly once. Take the paths from `git diff -z --name-only`, so names
  aren't quoted, list a rename under its new path, and drop duplicates.

## Mapping and verdict

Core severity maps as Critical to `blocking`, Important to `should_fix` and Suggestion to `nit`.
Ask-user findings from review-intent are `ask_user`. The wrapper decides which findings it reports,
and its own rules say how pre-existing ones enter.

`verdict` is `approve` only when there is no `blocking`, `should_fix` or `ask_user` finding,
`coverage.unreviewed` is empty and no review limitation remains. Nits alone don't stop `approve`.
`intent` `missing` stops `approve` only when review-intent's missing-intent mode is `blocking`.
The mode is `shadow` today, so missing intent alone doesn't stop it.
Anything else is `request_changes`. An unreviewed path is a review limitation in every wrapper.

A `request_changes` with no findings is valid. It means the review couldn't finish clean, for
example because of an unreviewed path or a limitation, and the report says why. `ask_user`
findings force `request_changes` but never go back to the author to fix. The user answers them.

A skipped review, from review-core's should-review gate or a closed or merged PR, still emits the
block: `request_changes`, no findings, every changed path in `unreviewed`, `risk.level` `medium`,
and a `risk.reason` that starts with `Skipped:` and gives the skip reason. A skip is never a clean
approval.

Uncommitted scope has no commit that holds what was reviewed, so it emits no block. The report
says the review was uncommitted and has no verdict block.

Check before emitting: both SHAs are 40 lowercase hex characters, `head_sha` equals
`git rev-parse HEAD` in the checkout and the head the caller pinned, every `path:line` passed
review-core's anchor check, and the two coverage lists together match the deduped output of
`git diff -z --name-only "$MERGE_BASE" "$HEAD_SHA"` exactly.

One exception: a standalone review-pr session that stops on a closed or merged PR has no checkout.
Its skip block takes `head_sha`, `base_sha` and the changed paths from the PR snapshot, and skips
the checkout and diff checks. The SHA format check still applies.
