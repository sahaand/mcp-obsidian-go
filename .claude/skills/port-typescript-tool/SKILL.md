---
name: port-typescript-tool
description: Port a single TypeScript MCP tool handler from reference/obsidian-claude-code-mcp/src/tools/ to a Go handler under internal/tools/. Use when adding a new tool to the Go server, or when the parity matrix in a phase spec marks a tool as "Port". Composes vault-path-safety and go-quality-gate. Not for transports (see mcp-transport-setup) or full subsystems (see analyze agent).
when_to_use: Adding a new MCP tool to mcp-obsidian-go by translating a specific TypeScript handler under reference/obsidian-claude-code-mcp/src/tools/ into a Go handler. Triggered explicitly by `/port-tool <ts-path>` or by an implementation agent following a phase spec row marked "Port".
---

# port-typescript-tool

This skill ports one TypeScript MCP tool handler to Go, end-to-end:
input schema, handler, registration, table-driven tests, doc snippet.
It assumes a phase spec already exists; see the `analyze` agent.

## Inputs

- `<ts-path>` — path to the TS source under
  `reference/obsidian-claude-code-mcp/src/tools/<x>.ts`. Either passed
  via `/port-tool <ts-path>` or named in the phase spec.
- Phase spec at `docs/phases/phase-<N>-tools-<group>.md` with the
  parity matrix row for this tool.

## Outputs

- `internal/tools/<group>/<feature>.go` — handler.
- `internal/tools/<group>/inputs.go` — JSON-tagged input struct
  (append; do not overwrite).
- `internal/tools/<group>/<feature>_test.go` — table-driven tests.
- `internal/tools/<group>/tools.go` — `Registrations()` updated to
  include the new tool.
- `docs/tools.md` — row for the new tool.

## Steps

### 1. Read the TS source

```bash
$EDITOR reference/obsidian-claude-code-mcp/src/tools/<x>.ts
```

Identify:

- Tool name (must match the TS string exactly — Claude Code uses it
  for routing).
- Input schema (JSON Schema).
- Behavior: filesystem ops, validation, error returns.
- Output shape.

### 2. Read the parity matrix

Open `docs/phases/phase-<N>-tools-<group>.md` and find the row for
this tool. Note "Port", "Adapt", "Drop" decisions.

### 3. Define the input struct

In `internal/tools/<group>/inputs.go` (append):

```go
// <ToolName>Input is the schema for the "<tool_name>" MCP tool.
type <ToolName>Input struct {
    Path string `json:"path" jsonschema:"description=Vault-relative path. Must not escape the vault root."`
    // ... other fields
}
```

Use `jsonschema:"description=..."` for every field. Mark optional
fields with `omitempty`. Pointer-or-zero for optional substructures.

### 4. Implement the handler

```go
// In internal/tools/<group>/<feature>.go
func <toolName>Handler(v *vault.Adapter) mcp.ToolHandler[<ToolName>Input] {
    return func(ctx context.Context, _ *mcp.CallToolRequest, in <ToolName>Input) (*mcp.CallToolResult, any, error) {
        abs, err := v.Resolve(in.Path)
        if err != nil { return nil, nil, err }
        // ... behavior mirroring TS ...
        return mcp.CallToolResultText(out), out, nil
    }
}
```

Rules:

- Every path goes through `v.Resolve` first. See
  `.claude/skills/vault-path-safety/SKILL.md`.
- Return typed errors from `vault` or this package, not `errors.New`.
- Logging via `slog`; no `fmt.Println`.

### 5. Register the tool

In `internal/tools/<group>/tools.go`, append to `Registrations`:

```go
{
    Name:        "<tool_name>",
    Description: "<one-line description, matches the TS plugin>",
    Tags:        []mcpserver.ToolTag{mcpserver.TagRead /* or TagWrite */},
    Register: func(s *mcp.Server) error {
        mcp.AddTool(s, &mcp.Tool{
            Name:        "<tool_name>",
            Description: "<...>",
        }, <toolName>Handler(deps.Vault))
        return nil
    },
},
```

Tag correctly:

- `TagRead` if the tool only reads.
- `TagWrite` if it modifies the vault.
- `TagIDE` only for IDE stubs (WebSocket-only surface).

### 6. Write the tests

In `internal/tools/<group>/<feature>_test.go`:

```go
func Test<ToolName>(t *testing.T) {
    v := newFixtureVault(t)
    cases := []struct {
        name    string
        in      <ToolName>Input
        want    <ToolName>Output
        wantErr error
    }{
        {name: "happy", in: ..., want: ...},
        {name: "traversal", in: <ToolName>Input{Path: "../etc/passwd"}, wantErr: vault.ErrEscape},
        {name: "missing", in: <ToolName>Input{Path: "no-such-file.md"}, wantErr: vault.ErrNotFound},
        // ... one case per spec row
    }
    for _, tc := range cases {
        t.Run(tc.name, func(t *testing.T) {
            got, err := <ToolName>(v, tc.in)
            if !errors.Is(err, tc.wantErr) { t.Fatalf("err=%v want %v", err, tc.wantErr) }
            if diff := cmp.Diff(tc.want, got); diff != "" { t.Fatalf("output diff:\n%s", diff) }
        })
    }
}
```

Required cases (minimum):

- Happy path.
- Path traversal (`vault.ErrEscape`).
- Missing file (`vault.ErrNotFound`) if applicable.
- One case per "Adapt" row in the parity matrix.

### 7. Update docs

Append a row to `docs/tools.md`:

```
| `<tool_name>` | <group> | <one-line description> | <TagRead\|TagWrite\|TagIDE> | Phase N |
```

### 8. Run the quality gate

```bash
make gate
```

If anything fails, fix the root cause and rerun. Do not silence
warnings.

## Done when

- New `.go` files compile.
- `go test ./internal/tools/<group>/... -race -count=1` passes.
- `golangci-lint run ./internal/tools/<group>/...` clean.
- `docs/tools.md` row present.
- Spec's parity matrix row for this tool can move from "Port" planned
  to "Port" done.
