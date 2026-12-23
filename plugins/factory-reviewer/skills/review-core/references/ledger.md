# Cross-round ledger

Standalone PR reviews keep their ledger under `LEDGER_ROOT`. Bind it to `$REVIEW_PR_LEDGER` when set,
otherwise `${XDG_STATE_HOME:-$HOME/.local/state}/review-pr`. Each PR uses
`REVIEW_DIR=$LEDGER_ROOT/reviews/<host>/<owner>/<repo>/<n>/`, lowercased.
Default output is `$REVIEW_DIR/round-<N>/`. Never edit `review.json`.
To keep using an existing ledger, export `REVIEW_PR_LEDGER` as the directory that holds its
`reviews/` tree, for example `export REVIEW_PR_LEDGER="$HOME/my-ledger"` in your shell profile.

| File | Contents |
|---|---|
| `context.md` | Purpose, design, key files, risks, path inventory and, on later rounds, "Changes since round N". |
| `findings.md` | Stable IDs `F1`, `F2`, etc. Each has severity, confidence, status, first round and short SHA, anchor, evidence, fix, classification and per-round history. |
| `rounds.md` | Round number, date, reviewed head SHA, finding IDs, summary and "not posted". Add review ID and URL only after a review actually exists. |

Statuses are `open`, `partially-addressed`, `addressed` or `withdrawn`. Bind `LAST_SHA` from the last
recorded round, never guess it. Reuse earlier IDs rather than duplicating findings. The caller
decides how to verify fixes and dispose of pre-existing findings.

Kernel lanes use only supplied prior-round context as read-only data, never the persistent
ledger or personal captain notes. Report missing history. Return ledger updates in allowed local
outputs, or the completion summary when files are forbidden. Never mutate the PR pack.
