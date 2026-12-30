# AIDE Plugin System (Future / Phase 3)

> **Status:** Deferred until Phase 1 (Context Engine + MCP) and Phase 2 (Desktop Tiling App) are working end-to-end.
>
> This document captures the design direction so Phase 1/2 stay plugin-ready without building a premature extension host.

## 1. Why Not VS Code Extensions?

- Microsoft legally restricts forks/third-party editors from using the official Visual Studio Marketplace.
- Open VSX has publisher gaps and cannot legally ship certain proprietary Microsoft extensions (C/C++, C#, WSL, Remote SSH).
- Building a VS Code-compatible extension host adds massive complexity unrelated to AIDE's core differentiator (Versioned Context Graph + Lean Multi-Agent Orchestration).

## 2. Core Approach: Thin Custom SDK over MCP + Manifest

Instead of inventing an isolated runtime from zero plugins, AIDE's future plugin SDK will layer **lightweight UI/hook manifests** on top of **MCP (Model Context Protocol)** and **ACP (Agent Client Protocol)**:

- **Tools & Data Providers:** Standard MCP servers (gives Day-1 compatibility with the existing MCP ecosystem).
- **Agents / Harnesses:** Standard ACP agents or CLI adapters.
- **UI & Workflow Hooks (AIDE Manifest):** Small `aide-plugin.json` describing:
  - Custom tile / panel contributions (e.g., graph viewer, DB inspector, API tester)
  - Slash commands / prompt templates
  - Context graph extractors / language analyzers (node & edge emitters)
  - Role-router presets (e.g., security auditor, migration reviewer)
  - Lifecycle hooks (`on_turn_end`, `on_checkpoint`, `on_file_changed`, `on_handoff`)

## 3. Target Plugin Types

1. **Graph Analyzer Plugins:** Emit nodes/edges into `.ai/cache/` for extra languages/frameworks (SQL, Terraform, Protobuf, custom DSLs).
2. **Context Provider Plugins:** Pull external state (issues, docs, API schemas) into compressed TOON/markdown nodes on demand.
3. **Agent / Role Plugins:** Package system instructions, model-tier preference, tool allowlist, and checklist rules.
4. **UI Tile Plugins:** Sandboxed WebView panels communicating with the host via a typed JSON-RPC bridge.

## 4. Security & Sandboxing Principles (When Built)

- Explicit capability permissions in `aide-plugin.json` (`fs:read`, `fs:write`, `net`, `process:spawn`, `context:read`, `context:write`).
- Per-codespace enable/disable (stored inside `.ai/` without hardcoding machine paths).
- Out-of-process execution by default (stdio/JSON-RPC), so a crashing plugin never freezes the IDE shell.
- No access to raw provider OAuth tokens or secrets.

## 5. What Phase 1/2 Must Keep Clean Now

- Expose the Context Graph, checkpoints, and lean search via a **stable local JSON-RPC / MCP API**.
- Keep internal events normalized (`canonical event schema`) so plugins can subscribe cleanly later.
- Never hardcode provider names, graph analyzers, or role presets into core UI components.
