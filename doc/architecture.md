# Architecture (Wails v3 + Go)

## 1. Why Wails v3 (Go)

- **Fast exports & builds:** Go compiles in seconds on Windows vs. minutes for Rust/Tauri cold builds.
- **Simple maintenance & AI coding speed:** Clean Go syntax, zero borrow-checker friction, automatic Go → TypeScript bindings in Wails v3.
- **Light desktop footprint:** Uses Windows **WebView2** (~10–25 MB binary, ~50–90 MB idle RAM) instead of bundling Chromium/Electron (~150–400 MB RAM).
- **No CGO traps on Windows:** Use **`web-tree-sitter` (WASM)** or pure-Go parsers for AST extraction so cross-compiling `windows/amd64` and `windows/arm64` stays effortless.

## 2. High-Level Layers

```text
+-------------------------------------------------------------------+
|  Web Frontend (TypeScript + Vite + Svelte/React in WebView2)      |
|  - Multi-codespace / multi-thread tiling layout                   |
|  - CodeMirror 6 (fast panes) / Monaco (heavy edit/diff view)      |
|  - Diff viewer + xterm.js PTY terminal                            |
|  - Context Graph explorer + Rules editor + Checkpoint timeline    |
+----------------------------- Wails IPC ---------------------------+
|  Go Backend Core (internal/*)                                     |
|  - codespace/   : UUID registry, folder relocation, watcher       |
|  - contextgit/  : Graph nodes/edges, checkpoints, SHA-256 + Git   |
|  - rules/       : Global + per-codespace rules & workflow gates   |
|  - providers/   : Local CLI detector, ACP client, process manager |
|  - router/      : Canonical events, role presets, handoff builder |
|  - lean/        : Prefix snapshot, TOON encoder, SQLite FTS5      |
|  - mcp/         : Local MCP server exposing Context Git & tools   |
|  - updater/     : Checks GitHub latest.json + SHA256SUMS.txt      |
+----------------------------- Local OS ----------------------------+
|  External unmodified CLIs (claude, codex, opencode, gemini, ACP)  |
|  Optional Git CLI (worktrees, diffs, commit SHAs when .git exists)|
|  Project folder (.ai/ committed/exported, .ai/cache/ gitignored)  |
+-------------------------------------------------------------------+
```

## 3. Frontend Modules (No VS Code Fork)

| Feature | Module / Approach | Notes |
| :--- | :--- | :--- |
| Fast code viewing / quick edits | **CodeMirror 6** | Very light RAM even with many tiled panes open |
| Full IDE-like editing / inline diff | **Monaco Editor** (lazy-loaded) | Mount only active/focused edit or diff pane to cap WebView2 RAM |
| Integrated terminal | **xterm.js** + Windows ConPTY | Spawned per thread/codespace from Go |
| Syntax / symbols / AST | **`web-tree-sitter` (WASM)** | Cross-platform, zero CGO, fast incremental parsing |
| File search | Built-in Go ripgrep-style walker (or bundled `rg`) | Respects `.gitignore` |
| Escape hatch | 1-click **"Open in VS Code / Zed"** | Never trap the user inside AIDE for heavy debugging |

## 4. Relocatable Codespaces

Every project gets a stable **UUID** stored inside `.ai/codespace.json`.

- **Global app DB** (`%AppData%\AIDE\registry.db`): maps `codespace_id → last_known_abs_path`.
- **Inside project `.ai/`**: **only relative paths** (e.g., `src/auth/login.ts`), never `D:\Project\AIDE\...`.
- **Moving a project** (`D:\Project\AIDE` → `D:\coding\AIDE`):
  1. User clicks **Relocate** (or drops the folder in).
  2. AIDE reads `.ai/codespace.json`, matches the UUID, updates `registry.db`.
  3. All threads, checkpoints, rules, graph nodes, and handoffs continue working immediately.

## 5. Parallel Thread Safety

- When a codespace uses Git: optional **Git worktree per thread** (so two agents editing in parallel never collide).
- When a codespace does not use Git: lock-aware file access warnings if two active threads target the same file/domain node.

## 6. Suggested Repository Layout

```text
AIDE/
  .github/workflows/release.yml
  deploy/
    aide-setup-amd64.iss
    aide-setup-arm64.iss
  cmd/
    aide/              # Wails v3 desktop entrypoint
    aide-cli/          # Optional headless CLI + MCP server binary
  internal/
    codespace/
    contextgit/
    rules/
    providers/
    router/
    lean/
    mcp/
    updater/
  ui/                  # Vite + TypeScript frontend
  doc/                 # Human docs (only updated when requested)
  LICENSE              # GPL-3.0
  README.md
```

## 7. Data Locations (Windows)

| Path | Contents |
| :--- | :--- |
| `%AppData%\AIDE\config.toml` | Global settings, UI layout, default role router |
| `%AppData%\AIDE\rules.md` | Global user rules (applied across all codespaces) |
| `%AppData%\AIDE\registry.db` | Codespace UUID → local folder path map |
| `<project>\.ai\` | Portable, exportable project context (see [context-git.md](./context-git.md)) |
| `<project>\.ai\cache\` | Disposable local caches (SQLite FTS5 logs, rebuildable AST index) |
