# Severity

Confidence says whether a finding is real, severity says how much it hurts. Every review wrapper
uses this one scale in its findings, report, verdict and review log entry, the same names the
kernel stores. The parent traces reachable behavior and consequences before assigning severity.

| Severity | Required impact | Draft prefix |
|---|---|---|
| `blocking` | Reachable serious harm: incorrect results, data loss, security violation or loss of required service. Explain why it must be fixed before merge. | None |
| `should_fix` | A concrete defect the PR should fix before it merges, such as wrong behavior on a reachable path without serious harm, a partial fix of its own bug class or changed behavior with no test. | None |
| `nit` | Optional clarity or design improvement with no demonstrated functional harm, worth raising. | `Nit:` for clarity, `Optional:` for design |

Both `blocking` and `should_fix` block the merge recommendation: a head is clean only with 0 of
each. Nits never block. Prefixes belong to severity, not voice. A false comment is not
automatically `blocking`. Stale symbol references without behavioral consequences are nits or
excluded. Representable invalid states are not `blocking` if runtime checks reject them before
harm. A role's confidence or issue category never substitutes for impact evidence.
