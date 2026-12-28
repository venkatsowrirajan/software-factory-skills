# Simplification lens

Run this pass only when the brief asks for simplification suggestions, for example when the
captain wants cleanup ideas on someone else's PR. Skip it otherwise.

It's read-only. Never edit the code, and never load or run the `simplify` skill, which belongs to
dev lanes. Read the changed code in the pinned range only, and look for:

- **Structure.** Nesting three or more levels deep, functions over about 50 lines, nested
  ternaries, a boolean flag that picks behavior, a layer that only forwards a call.
- **Naming.** Vague names such as `data`, `result` or `tmp`, and names that promise more or less
  than the thing does.
- **Redundancy.** Duplicated logic, dead or unreachable code, unused parameters, a helper or
  interface used in exactly one place, and guards for states an upstream check already rules out.

Keep a suggestion only when the simpler version keeps every behavior and is easier to read, not
just shorter. If it would change behavior, it isn't a simplification. Judge it as a normal finding
instead.

Report each suggestion as a `nit` with the location, what to simplify and the simpler shape. A
simplification suggestion is never `should_fix` or `blocking`, and it never changes the verdict.
