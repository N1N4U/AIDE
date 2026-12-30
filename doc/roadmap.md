# AIDE Roadmap

## Phase 1 — Core Engine, Context Git & Rules (CLI + MCP First)

**Goal:** Deliver real daily token savings and reliable context continuity *before* spending time on desktop UI polish.

- [ ] Initialize `N1N4U/AIDE` repo (GPL-3.0, Go module, `.gitignore`, GitHub Actions skeleton)
- [ ] `internal/codespace`: UUID generation (`codespace.json`), global `registry.db`, folder relocation
- [ ] `internal/contextgit`: `.ai/` layout, node `.md`/`.toon` read/write, `edges.jsonl`, append-only `commits.jsonl`, SHA-256 `files.json` + optional real `.git/` diff integration
- [ ] Backend-owned auto-checkpointing (file hash diffing, stale-node flagging)
- [ ] `internal/lean`: prefix-stable `snapshot.md` builder, `index.toon` encoder, SQLite FTS5 output sandbox (`outputs.db`)
- [ ] `internal/rules`: global + per-codespace `rules.md` loader, pipeline stage tracking, deterministic gate verifier (`build`, `fix`, `commit`, `list_changes`)
- [ ] `internal/mcp`: local MCP server exposing Context Git, handoff, rules, and `lean_search` to any existing tool (Claude Code, Codex, OpenCode, Antigravity, T3 Code)

## Phase 2 — Wails v3 Desktop App & Multi-Provider Orchestration

**Goal:** Unified tiling desktop app on Windows (AMD64 + ARM64) with clean-room BYOS provider spawning.

- [ ] Wails v3 (Go) desktop shell + Vite TypeScript UI + automatic Go→TS bindings
- [ ] Multi-codespace / multi-thread tiling workspace UI
- [ ] `internal/providers`: detect & spawn unmodified local CLIs (`claude`, `codex`, `opencode`, `gemini`, generic **ACP** adapter)
- [ ] Canonical internal event schema + structured `handoff.md` builder for provider switching
- [ ] Role-based routing UI (`research`, `architect`, `coder`, `fixer`, `auditor`) + parent→child delegation
- [ ] Lightweight editor panes (CodeMirror 6), lazy-loaded Monaco edit/diff view, `xterm.js` + ConPTY terminal, `web-tree-sitter` (WASM) symbol extractor
- [ ] Git worktree per thread (when repo uses Git)
- [ ] Interactive Context Graph explorer + checkpoint timeline + Rules editor UI
- [ ] `internal/updater` + Inno Setup online installers (`amd64` / `arm64`) + GitHub Actions release pipeline (`latest.json`, `SHA256SUMS.txt`)

## Phase 3 — Custom Plugin SDK & Polish (Deferred)

**Goal:** Extensibility once Phase 1 & 2 are proven in daily use (see [plugins.md](./plugins.md)).

- [ ] Thin custom plugin SDK layered over MCP + `aide-plugin.json` manifest
- [ ] Sandboxed WebView UI tile plugins & lifecycle hooks
- [ ] Optional LLMLingua-2 prose-only compressor plugin
- [ ] Optional Linux / macOS release targets (same Wails v3 + Go pipeline)
