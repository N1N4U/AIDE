# AIDE — Design Documentation Index

> **Status:** Pre-implementation specification  
> **Repository:** `https://github.com/N1N4U/AIDE` (Public)  
> **License:** GPL-3.0 (matching [N1N4U/dcp](https://github.com/N1N4U/dcp))  
> **Stack:** **Wails v3 (Go)** + Web UI (WebView2 on Windows)  
> **Release targets (initial):** Windows AMD64 & ARM64 `.exe`, Inno Setup online `setup.exe` (AMD64 & ARM64), `latest.json`, `SHA256SUMS.txt`

## Core Decisions Locked In

1. **No VS Code fork.** Compose lightweight community modules inside **Wails v3 (Go)** for fast builds (2–5s), clean Go→TS bindings, and low iteration friction.
2. **Versioned Context Graph ("Context Git") built in-house.** No hard dependency on `graphy`; our own lightweight node/edge graph + append-only checkpoint log in `.ai/`.
3. **Backend-owned auto-checkpointing.** The AI never has to "remember" to commit context—AIDE's Go backend updates hashes and writes checkpoints deterministically.
4. **Works with or without real Git.** Always-on SHA-256 content-hash tracking inside `.ai/`; real `.git/` is used as a fast diff/branch/worktree booster when present.
5. **Global & Per-Codespace Rules.** Enforced workflow gates (e.g., `research → plan → code → fix → commit → build → list changes → list test steps`) injected and checked across *any* AI provider.
6. **Clean-room BYOS provider spawning.** Detect and spawn official unmodified local CLIs (`claude`, `codex`, `opencode`, `gemini`, ACP agents) — never extract consumer OAuth tokens.
7. **Token discipline.** Prefix-stable snapshots ("custom KV cache" doc), **TOON** for structured data, concise English Markdown for intent/rules, SQLite FTS5 for huge CLI outputs, optional LLMLingua-2 for noisy blobs only, and **no invented cryptic dialect**.
8. **Human `doc/` is opt-in only.** Never waste tokens auto-generating human documentation unless the user explicitly asks for it.

## Documents

| File | Purpose |
| :--- | :--- |
| [architecture.md](./architecture.md) | Wails v3 (Go) shell, editor/terminal/diff modules, tiling UI, relocatable codespaces |
| [context-git.md](./context-git.md) | Built-in Versioned Context Graph, exact `.ai/` file formats, Git + non-Git freshness |
| [rules-and-workflows.md](./rules-and-workflows.md) | Global & per-codespace rules, enforced workflow gates, checklist verification |
| [providers-and-routing.md](./providers-and-routing.md) | Clean-room CLI/ACP spawning, canonical event schema, handoffs, role routing |
| [lean-mode.md](./lean-mode.md) | Prefix-stable snapshot, TOON compression, SQLite FTS5 output sandbox, LLMLingua-2 |
| [release-and-ci.md](./release-and-ci.md) | GitHub Actions, Windows AMD64/ARM64 `.exe`, Inno Setup installers, `latest.json`, `SHA256SUMS.txt` |
| [plugins.md](./plugins.md) | Deferred Phase 3 custom plugin SDK layered over MCP + manifest hooks |
| [roadmap.md](./roadmap.md) | Phased MVP roadmap (Phase 1 → Phase 2 → Phase 3) |
