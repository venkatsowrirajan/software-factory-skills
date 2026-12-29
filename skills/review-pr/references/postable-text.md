# Final pass for text under the user's name

Use only for comments on others' PRs, replies on the user's own PR threads, PR descriptions and
other text delivered under their name. Reports, evidence and kernel verdicts get the
[report voice pass](report-voice.md) instead. The prose of the [review log entry](review-log.md)
that ends a review-pr report also goes into the PR description, so run only check 2 on it.

Freeze the ordered core findings first: IDs, severity, confidence, path, side, line, evidence,
classification and fixes. Apply severity prefixes from core before the voice pass.
Invoke the `write-like-me` skill. If the name is ambiguous, use any listed copy. They are identical.
Use the **review-comment** register for others' code, the corresponding register for replies or PR
descriptions.

The voice rewrites wording only. It must not add, drop or reorder findings, change severity,
prefixes or anchors, weaken evidence, or alter the requested fix. Only the voice skill reads the
user's rules and profile. Ask it to return the banned-word list needed for checking along with its
rewrite, outside postable text. If unavailable, say so and never claim personal-voice compliance.
Check 2 is then incomplete, and an incomplete check 2 is a review limitation. In review-pr that
always applies, since every report ends with a review log entry that runs check 2, so the review
log result can't be `clean` and the suggested event can't be `APPROVE`. In `review`, it blocks
kernel `approve` only when the review has postable text to check.

After rewriting, run mechanical checks, not just another prose read:

1. Compare frozen IDs and order, severities, prefixes and path/side/line tuples with the rewritten
   structured draft. Reject any difference, restore the frozen facts and rewrite wording only.
2. Scan all postable strings for U+2014, `;` and every banned word or phrase supplied by the voice
   skill's rules check. Use case-insensitive whole-word or whole-phrase matching, escape literals,
   and fail on any match. If the list is unavailable, report the check as incomplete.
3. Revalidate every inline anchor against the pinned diff's changed intervals using the core
   algorithm. Any invalid anchor blocks that draft. Never move an anchor just to make a check pass.

Resolve failed checks before presenting text as ready for approval. Keep evidence and check results
in the report, not in postable text.
