# Versioned Context Graph ("Context Git") & `.ai/` File Formats

> Built entirely in-house inside AIDE (no dependency on `graphy`).  
> Combines **hierarchical domain memory + AST-style code graph + append-only checkpoints** synced with **real Git (when present)** and **SHA-256 content hashes (always)**.

## 1. Exact `.ai/` Folder Layout & File Formats

These are the exact languages/formats stored inside `<project>/.ai/` and what the AI actually reads:

```text
<project>/
  AGENTS.md                    # Optional thin pointer (only if user wants external CLIs to auto-load it)
  .ai/
    codespace.json             # JSON: stable UUID, schema version, name, created_at
    index.toon                 # TOON: compact root router (all nodes, edges, git/hash status)
    snapshot.md                # Prefix-stable "custom KV cache" bootstrap doc (auto-built)
    rules.md                   # Markdown: per-codespace rules & workflow gates (concise English)
    roles.json                 # JSON: optional per-codespace model/role overrides
    graph/
      nodes/
        auth.md                # Markdown frontmatter (YAML) + concise intent/invariants
        auth.toon              # TOON: compact symbol/file/dependency slice for `auth`
        db.md
        db.toon
      edges.jsonl              # JSONL: typed graph edges (calls, depends_on, decided_by, invalidated_by)
    threads/
      <thread-id>/
        meta.json              # JSON: title, active node(s), branch/worktree, provider history
        handoff.md             # Markdown: crisp structured handoff packet for next AI/provider
        events.jsonl           # JSONL: append-only normalized thread log (summary refs, not raw noise)
    checkpoints/
      commits.jsonl            # JSONL: append-only Context Git log (commit id, parent, nodes, hashes)
      files.json               # JSON: relative_path -> { sha256, size, mtime_ns, node_ids }
    cache/                     # GITIGNORED — disposable, machine-local
      outputs.db               # SQLite + FTS5: bulky CLI/build/test logs (lean mode)
      ast.db                   # SQLite: rebuildable Tree-sitter symbol/reference cache
```

### Why Each Format?

| Format | Used For | Why AI Loves It |
| :--- | :--- | :--- |
| **Markdown (`.md`)** | Intent, invariants, architecture "why", rules, handoffs, prefix snapshot | LLMs reason best on concise plain English; human-editable too |
| **YAML frontmatter** | Small metadata header on node `.md` files (`id`, `git_sha`, `files`, `status`) | Trivial to parse in Go and easy for AI to read |
| **TOON (`.toon`)** | File maps, symbol tables, node/edge indexes, task lists | Cuts repeated JSON keys/braces while staying readable and BPE-friendly |
| **JSONL (`.jsonl`)** | Append-only edges, checkpoints, thread events | Git-merge-friendly, streamable, diffable, never silently overwrites history |
| **JSON (`.json`)** | Small config/manifest files (`codespace.json`, `meta.json`, `roles.json`) | Strict schema validation in Go |
| **SQLite + FTS5 (`.db`)** | Disposable local caches (`outputs.db`, `ast.db`) | Fast sub-millisecond full-text search without bloating context windows |

> **No invented cryptic AI-only dialect.** Unknown symbols fragment BPE tokens and degrade reasoning. Concise Markdown + TOON gives real token savings without losing accuracy.

## 2. Node Example (`.ai/graph/nodes/auth.md`)

```markdown
---
id: auth
status: fresh            # fresh | stale | needs_review
verified_git_sha: a1b2c3d
files:
  - internal/auth/login.go
  - internal/auth/jwt.go
edges_out: [db, config]
last_checkpoint: cp_0042
---
# auth

- Issues HS256 JWTs (15m access, 7d refresh stored in `db.sessions`).
- Invariant: never accept `alg: none`; clock skew tolerance is 30s.
- Decision (cp_0019): moved password hashing from bcrypt to argon2id.
```

## 3. Compact Index Example (`.ai/index.toon`)

```text
nodes[3]{id,status,files,deps,checkpoint}:
  auth,fresh,2,db|config,cp_0042
  db,fresh,4,,cp_0038
  router,stale,3,auth,cp_0031
```

Reading this tiny index (~30–100 tokens) tells any AI *which* node to open without reading the whole repository.

## 4. Backend-Owned Auto-Checkpointing (AI Cannot Forget)

The **Go backend** creates Context Git checkpoints automatically—never relying on the AI prompt to remember:

1. **Triggers:**
   - End of every agent turn that modified files
   - Explicit user checkpoint button / task completion
   - Before switching providers or creating a handoff packet
2. **Deterministic steps run by Go:**
   - Walk changed files (or `git status --porcelain` if `.git/` exists).
   - Compute SHA-256 hashes (using `mtime` + size fast-path).
   - Map changed relative paths → affected graph `node_id`s.
   - Update `checkpoints/files.json` and append a record to `checkpoints/commits.jsonl`.
   - Attach `git_sha` (if Git exists) and changed-line summary.
   - Mark affected nodes as `fresh` (if updated this turn) or `stale` (if edited externally by a human).
3. **Optional lightweight intent summary:**
   - If the AI produced a structured end-of-turn block (or a tiny cheap model extracts 1–3 bullets), append the "why" line to the node's decision log. Even if the AI skips it, the structural checkpoint + hash record is **still written**.

## 5. With Git vs. Without Git

| Capability | Project **has `.git/`** | Project **has NO `.git/`** |
| :--- | :--- | :--- |
| Detect human edits outside AIDE | `git status` + `git diff` (fast) | SHA-256 hash diff vs `checkpoints/files.json` |
| Staleness flag on context nodes | `verified_git_sha` + file hashes | File SHA-256 hashes |
| Incremental re-read for AI | Feed only `git diff <verified_sha> -- <files>` | Feed changed file list + affected symbols |
| Parallel thread isolation | Git worktree per thread | Lock warning on overlapping files |
| Rewind context history | Walk `commits.jsonl` + real Git commits | Walk `commits.jsonl` |

**No need to reimplement Git.** AIDE's append-only `commits.jsonl` + `files.json` handles Context Git everywhere, and seamlessly hooks into real Git when present.

## 6. Exporting & Moving Context

- Everything portable lives inside `.ai/` (excluding `.ai/cache/`).
- Copy or commit `.ai/` to another machine/repo → AIDE reads `codespace.json`, rebuilds `.ai/cache/`, and restores the full graph, rules, threads, and checkpoints.
- Use `.ai/.gitignore` containing `cache/` so disposable SQLite caches are never committed.
