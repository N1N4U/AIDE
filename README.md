# AIDE

**Agentic Integrated Development Environment** — a lightweight, local-first **Wails v3 (Go)** desktop app and **Context Git** engine for multi-provider AI coding.

- **License:** [GPL-3.0](./LICENSE)
- **Specs & design docs:** [doc/](./doc/README.md)

## Phase 1 (Current)

Pure Go (`CGO_ENABLED=0`) core engine + CLI + **MCP over stdio** server (`cmd/aide-cli`):

- **Relocatable Codespaces** (`internal/codespace`): stable UUID in `.ai/codespace.json` mapped via `%AppData%\AIDE\registry.db`. Move a folder anywhere and keep all context.
- **Versioned Context Graph ("Context Git")** (`internal/contextgit`): node `.md`/`.toon` files, append-only `edges.jsonl` & `commits.jsonl`, backend-owned auto-checkpointing with SHA-256 content hashes (always on) + real Git diff/SHA integration (when `.git/` exists).
- **Lean Mode** (`internal/lean`): prefix-stable `.ai/snapshot.md`, compact `.ai/index.toon` encoder, and SQLite FTS5 output sandbox (`.ai/cache/outputs.db`) so bulky logs stay out of the LLM context window.
- **Rules & Workflow Gates** (`internal/rules`): global (`%AppData%\AIDE\rules.md`) + per-codespace (`.ai/rules.md`) rules with warn-by-default or `strict: true` gate verification.
- **MCP Server (stdio)** (`internal/mcp`): plug AIDE's Context Git, rules, handoffs, and `lean_search` straight into Claude Code, Codex, OpenCode, Antigravity, or T3 Code.

## Quick Start

```powershell
# Build Phase 1 CLI + MCP server
go build -o dist/aide-cli.exe ./cmd/aide-cli

# Initialize a relocatable codespace in the current project
.\dist\aide-cli.exe init

# Run a deterministic Context Git checkpoint
.\dist\aide-cli.exe checkpoint -m "Initial snapshot"

# Inspect context status, nodes, and rules
.\dist\aide-cli.exe status

# Generate prefix-stable snapshot + compact TOON index
.\dist\aide-cli.exe snapshot

# Run the MCP server over stdio
.\dist\aide-cli.exe mcp
```

## Build Cross-Platform Windows Binaries

```powershell
$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"; go build -o dist/aide-windows-amd64.exe ./cmd/aide-cli
$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="arm64"; go build -o dist/aide-windows-arm64.exe ./cmd/aide-cli
```
