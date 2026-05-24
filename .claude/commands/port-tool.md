---
description: Port a TypeScript MCP tool from reference/obsidian-claude-code-mcp/src/tools/ to Go. Argument is the TS file path.
argument-hint: <ts-tool-path>
---

# /port-tool

Wraps the `port-typescript-tool` skill. Use it like:

```
/port-tool reference/obsidian-claude-code-mcp/src/tools/general-tools.ts
```

You will be invoking the **port-typescript-tool** skill with the
argument above. Follow its workflow end-to-end:

1. Read the TS file and identify the tool (or tools) defined there.
2. Locate the parity row in the active phase spec
   (`docs/phases/phase-<N>-tools-*.md`). If no spec row exists, **stop
   and tell the user** — the `analyze` agent must run first.
3. Implement input struct, handler, registration, and tests under
   `internal/tools/<group>/`.
4. Update `docs/tools.md` with the new row.
5. Run `make gate` and fix any failures at the root cause.
6. Report back: files changed, test summary, lint summary, docs touched.

The argument `$1` (or whatever the user supplied) is the TS path. If
it is not a path under `reference/obsidian-claude-code-mcp/src/`,
reject the invocation.
