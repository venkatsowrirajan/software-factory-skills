# Voice pass on review reports

Every review-pr and review report gets the
[report voice pass](../../write-like-me/references/report-voice.md) on its prose. That covers the
report file, the lane's summary for summary-only briefs, kernel verdict text and the standalone
report for the author. Postable drafts get the stricter
[final pass](postable-text.md) instead. This file adds the review order, the review facts to
freeze and what a missing voice skill blocks.

Per VISION.md, this pass is unmeasured until review and review-pr have an eval suite.

## Order

1. Write the report body and freeze it as described below.
2. Run this pass on the body. It skips postable drafts embedded in the report or the lane's
   summary, such as inline comment bodies and the review body on a summary-only brief. Those
   already passed postable-text's checks and stay as they are.
3. review-pr only: build the [review log entry](review-log.md) and append it. It gets its own voice
   pass and checks there, so this pass skips the whole entry, markers, first line and prose lines
   alike.
4. review-pr only: then update the ledger, either standalone ledger files or the local updates a
   lane returns.

## Freeze

On top of what the shared pass freezes, record the review facts: finding IDs and order, severity,
confidence, classification, path, side, line, test results and counts.

## Rewrite

The shared pass covers the prose: the summary and overall take, each finding's description,
evidence and fix, earlier-finding status, the reasons under "Dropped, user's call", commands-run
notes and limitations.

## Check

Run the shared check, then compare the review facts above with the frozen copy.

If the voice skill is unavailable, say so in the report and don't claim the report sounds like the
user. In `review`, that note on its own is about wording, so it is not a review limitation and
doesn't block kernel `approve` or a clean standalone report. In review-pr it always blocks. Every
review-pr report ends with a review log entry that runs postable-text check 2, and without the
voice skill check 2 has no banned-word list and is incomplete. An incomplete check 2 is a review
limitation, so the review log result can't be `clean` and the suggested event can't be `APPROVE`.
