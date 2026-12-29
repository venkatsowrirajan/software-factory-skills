# Vendored kernel contract

`contract.json` is agent-kernel's skills pack contract, version 1, exactly as `ak skills contract -json` prints it. Skillcheck embeds it and holds the pack to it: the verdict example against its verdict schema, `registry.json` against its graph v1 schema, the kernel tools each skill names against its role, and the kernel's start triggers against the entry skills.

Source: agent-kernel commit a49083ada74f965cd00119213ba7eebd0530b8b7 (PR 504).

To refresh it, build `ak` at the new kernel commit, then run this from the repo root and update the commit above:

```
ak skills contract -json > tools/skillcheck/contract/contract.json
```

Skillcheck reads contract 1 only. A new contract version is a skillcheck change, not just a new file.
