# Cross-round ledger

Standalone PR reviews use `REVIEW_DIR=~/.relay/reviews/<host>/<owner>/<repo>/<n>/`, lowercased.
Default output is `$REVIEW_DIR/round-<N>/`. Never edit `review.json`.

| File | Contents |
|---|---|
| `context.md` | Purpose, design, key files, risks, path inventory and, on later rounds, "Changes since round N". |
| `findings.md` | Stable IDs `F1`, `F2`, etc. Each has severity, confidence, status, first round and short SHA, anchor, evidence, fix, classification and per-round history. |
| `rounds.md` | Round number, date, reviewed head SHA, finding IDs, summary and "not posted". Add review ID and URL only after a review actually exists. |

Statuses are `open`, `partially-addressed`, `addressed` or `withdrawn`. Bind `LAST_SHA` from the last
recorded round, never guess it. Reuse earlier IDs rather than duplicating findings. The caller
decides how to verify fixes and dispose of pre-existing findings.

Kernel lanes use only supplied prior-round context as read-only data, never the persistent home
ledger or personal captain notes. Report missing history. Return ledger updates in allowed local
outputs, or the completion summary when files are forbidden. Never mutate the PR pack.
