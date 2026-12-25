# Review verdict, schema 1

Every `review` and `review-pr` report ends in one typed verdict block. It sits after the
human-readable report, and in review-pr just before the review log entry. A tool stores it against
the reviewed head, so the block is data, not prose, and the voice pass keeps it exact.

The block is a fenced block whose opening line is exactly ```` ```json review-verdict ````, holding
one JSON object. Emit exactly one per report. Parsers take the last one.

```json review-verdict
{
  "schema": 1,
  "head_sha": "3f9c2ab0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6",
  "base_sha": "9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b",
  "verdict": "request_changes",
  "risk": {"level": "medium", "reason": "Retry logic changed in the shared client, covered by tests."},
  "findings": [
    {
      "severity": "blocking",
      "where": "internal/client/retry.go:42",
      "text": "The retry path drops the first error, so callers see success. Return it.",
      "confidence": 90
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
- `risk`: `level` is `low`, `medium` or `high`, and `reason` is one line, from review-intent.
- `findings`: every finding reported at this head, possibly empty. Each has:
  - `severity`: `blocking`, `should_fix`, `nit` or `ask_user`.
  - `where`: `path:line` on the reviewed head, a validated review-core anchor.
  - `text`: what is wrong and the fix, or for `ask_user` the question.
  - `confidence`: an integer from 80 to 100, review-core's score.
- `coverage`: `reviewed` and `unreviewed`, review-intent's lists of changed paths. Together they
  hold every changed path once.

## Mapping and verdict

Core severity maps as Critical to `blocking`, Important to `should_fix` and Suggestion to `nit`.
Ask-user findings from review-intent are `ask_user`. The wrapper decides which findings it reports,
and its own rules say how pre-existing ones enter.

`verdict` is `approve` only when there is no `blocking` finding, `coverage.unreviewed` is empty and
no review limitation blocks a clean result. Otherwise it is `request_changes`. An unreviewed path
is a review limitation in every wrapper. A `request_changes` with no `blocking` finding means the
review could not finish clean, and the report says why.
`ask_user` findings never send the change back to the author, but the user must answer them
before anyone treats the change as ready to merge.

Check before emitting: both SHAs are 40 lowercase hex characters, the head matches
`git rev-parse HEAD_SHA^{commit}`, every `where` passed review-core's anchor check, and the two
coverage lists match the scope command's changed paths exactly.
