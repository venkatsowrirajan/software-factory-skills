# Model routing

The pack never names a model and ships no routing policy. agent-kernel picks
the model, effort and capacity for every run, and the model stays fixed for
that run.

A skill, or a review-core agent file, may give a capability tier hint such as
`frontier`, `strong` or `fast`, with named constraints. No skill carries one
today. A hint is a floor, not a ranking, and the tier and constraint names are
the ones agent-kernel publishes. agent-kernel owns everything that turns a hint
into a model: the catalog, the mapping, overrides, leases, floors and
escalation. Its design is in agent-kernel's [model catalog][catalog].

Skills stay harness-agnostic. A step works the same on Claude and Copilot and
never names a model family, so a hint says what the work needs, not where it
runs.

[catalog]: https://github.com/venkatsowrirajan/agent-kernel/blob/main/docs/design/model-catalog.md
