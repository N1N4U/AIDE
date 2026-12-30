# Lean Mode & Token Optimization

> Goal: maximize useful coding work per token without sacrificing accuracy or inventing fragile cryptic languages.

## 1. The 4-Layer Token Strategy

### Layer 1 — Prefix-Stable Snapshot ("Custom KV Cache" Doc)
- File: `.ai/snapshot.md` (auto-generated deterministically by Go backend).
- **Fixed section order** every time:
  1. Codespace identity & stack summary
  2. Active global + per-codespace rules
  3. Compact node index (`.ai/index.toon`)
  4. Active workflow stage rules
- **Why it wins:**
  - Costs ~800–2,500 tokens up front instead of 15,000–60,000 tokens from re-explaining or scanning 20 files.
  - Because the prefix stays byte-stable across turns, the active provider warms **its own** KV cache immediately and serves subsequent turns at steep cache-read discounts.

### Layer 2 — Structural Compression with TOON
- Use **TOON** (tabular / YAML-like compact notation) for **structured data**:
  - `.ai/index.toon` (nodes, statuses, counts, deps)
  - `.ai/graph/nodes/<id>.toon` (symbols, signatures, file paths, imports)
  - Task lists, changed-file lists, edge tables
- Saves structural token overhead (repeated JSON keys, quotes, braces) while staying readable and BPE-friendly.

### Layer 3 — SQLite FTS5 Tool-Output Sandbox (Context Mode Pattern)
- Bulky CLI outputs (build errors, test suites, stack traces, large logs) are **never** dumped raw into the LLM context window.
- Go backend stores the full raw output in `.ai/cache/outputs.db` (SQLite with **FTS5**).
- The agent receives:
  - Exit code + line count
  - Top relevant error/summary lines (e.g., 10–30 lines)
  - An `output_ref` handle so the agent can query exact matches via `lean_search(ref, query)` only if needed.

### Layer 4 — Optional LLMLingua-2 (Strict Guardrails)
- **Use only for:** huge noisy prose blobs (scraped web docs, long archived transcripts, verbose human logs).
- **Never use on:** source code, file paths, exact symbol names, security rules, or invariant specs (dropping a single word like `not` can invert meaning).

## 2. What We Explicitly Avoid

- **No invented cryptic AI-only dialect.** Unseen symbols/abbreviations fragment BPE tokenizers into *more* tokens and hurt reasoning accuracy.
- **No automatic human `doc/` generation.** Human documentation is created/updated **only when the user explicitly asks**, preventing wasted tokens on unrequested docs.
- **No blind full-repo file dumps.** Always route via `.ai/index.toon` → target node → exact changed files/diffs.

## 3. Lean Mode Presets

| Mode | Snapshot Budget | Node Slices | Tool Outputs | Auto Human Docs |
| :--- | :--- | :--- | :--- | :--- |
| `ultra-lean` | Compact (~800 tok) | Active node only | Summary + FTS5 ref | Off |
| `balanced` (default) | Standard (~1.5k tok) | Active + 1-hop stale/deps | Summary + top errors + FTS5 ref | Off |
| `full` | Expanded (~3k tok) | Active + neighbors + recent history | Larger inline excerpts | Off |
