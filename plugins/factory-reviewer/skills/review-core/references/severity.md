# Severity

Shared with `pr-fix`. Confidence says whether a finding is real, severity says how much it hurts.
The parent traces reachable behavior and consequences before assigning severity.

| Severity | Required impact | Draft prefix |
|---|---|---|
| Critical | Reachable serious harm: incorrect results, data loss, security violation or loss of required service. Explain why it must be fixed before merge. | None |
| Important | A concrete issue worth fixing, without demonstrated merge-blocking harm. | `FYI:` |
| Suggestion | Optional clarity or design improvement with no demonstrated functional harm, worth raising. | `Nit:` for clarity, `Optional:` for design |

Prefixes belong to severity, not voice. A false comment is not automatically Critical. Stale symbol
references without behavioral consequences are Suggestions or excluded. Representable invalid
states are not Critical if runtime checks reject them before harm. A role's confidence or issue
category never substitutes for impact evidence.
