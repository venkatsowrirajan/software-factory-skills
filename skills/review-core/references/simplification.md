# Simplification lens

Run this pass only when the brief asks for simplification suggestions, for example when the
captain wants cleanup ideas on someone else's PR. Skip it otherwise.

Invoke the `simplify` skill in suggest-only mode on the changed code in the pinned range. That mode
lists what simplify would change and never edits or commits, so the lens stays read-only. The rules
for what counts as a simplification live in `simplify` alone, so don't add a checklist here. If the
`simplify` skill isn't loaded, as in a session that installed only `factory-reviewer`, skip the
lens and say in the report that it didn't run and why.

If a suggestion would change behavior, it isn't a simplification. Judge it as a normal finding
instead.

Report each suggestion as a `nit` with the location, what to simplify and the simpler shape. A
simplification suggestion is never `should_fix` or `blocking`, and it never changes the verdict.
