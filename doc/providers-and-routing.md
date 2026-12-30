# Providers, Clean-Room BYOS Spawning & Role Routing

> **Clean-room architecture:** AIDE never copies T3 Code source code and never extracts consumer OAuth tokens.  
> It follows the same safe BYOS pattern: detect official unmodified CLIs already logged in on the user's machine, spawn them as child processes, and normalize everything into AIDE's canonical event schema.

## 1. Supported Provider Adapter Model

Every provider connects through a single Go interface (`internal/providers`):

```text
ProviderAdapter
  - Detect() -> (installed bool, version string, authHint string)
  - StartSession(cfg SessionConfig) -> (Session, error)
  - SendTurn(ctx, prompt, attachments) -> <-chan CanonicalEvent
  - RespondPermission(reqID, allow bool) -> error
  - Stop() -> error
```

### Initial Adapter Targets
1. **ACP (Agent Client Protocol) generic adapter** — JSON-RPC 2.0 over `stdio` (works out of the box with ACP-compatible agents).
2. **Official CLI adapters** — Spawn unmodified local binaries on `PATH` using the user's existing login:
   - `claude` (Claude Code CLI)
   - `codex` (OpenAI Codex CLI)
   - `opencode` (OpenCode CLI)
   - `gemini` / other local CLIs as added

### Why This Is ToS-Safe
- Consumer subscriptions (e.g., Claude Pro/Max) stay strictly inside their official unmodified CLI binary.
- Zero token scraping, zero OAuth proxying, zero credential copying.
- Optional direct API-key adapters can also be added later without changing the canonical schema.

## 2. Canonical Internal Event Schema

Different CLIs emit wildly different wire formats, tool-call IDs, and opaque thinking signatures. AIDE normalizes every stream into one provider-agnostic event format stored in `threads/<id>/events.jsonl`:

- `turn_started` (`turn_id`, `provider`, `model`, `role`, `stage`)
- `text_delta` (`text`)
- `tool_call` (`canonical_id`, `tool_name`, `args_summary`)
- `tool_result` (`canonical_id`, `exit_code`, `summary`, `fts_ref`)
- `file_changed` (`rel_path`, `sha256_after`, `node_ids`)
- `permission_request` (`req_id`, `action`, `target`)
- `checkpoint_created` (`checkpoint_id`, `git_sha`)
- `turn_completed` (`status`, `usage_tokens`, `cost_hint`)
- `error` (`code`, `message`, `recoverable`)

**Key rule:** Foreign provider-specific thinking/reasoning signatures and raw tool IDs are **never** replayed into a different provider.

## 3. Switching AI / Providers via Structured Handoff Packets

Instead of dumping a raw 100k-token chat transcript into a new provider (expensive cache miss + noisy context):

1. AIDE generates a crisp `.ai/threads/<id>/handoff.md` (~500–1,500 tokens):
   - **Goal & active workflow stage**
   - **Verified decisions & constraints** (from graph nodes + thread)
   - **Active graph node(s)** (`auth`, `db`) + freshness status
   - **Files modified so far** (from deterministic backend diff)
   - **Open issues / failing tests / next step**
2. New provider receives: **`snapshot.md` (prefix-stable) + `handoff.md` + relevant node `.toon`/`.md` slices**.
3. Result: ~80–90% context retention at a fraction of the tokens, with zero signature/tool-format errors.

## 4. Role-Based Multi-Agent Routing

Users assign provider + model tiers to roles globally (and override per codespace in `.ai/roles.json`):

| Role | Typical Tier | Responsibility |
| :--- | :--- | :--- |
| `research` | High reasoning | Read index/nodes/code, map blast radius, surface risks |
| `architect` | High reasoning | Produce plan, file list, invariants, acceptance criteria |
| `coder` | Fast / cheap | Execute approved plan cleanly inside scoped files |
| `fixer` | Fast / cheap | Fix lint/test/build errors from captured output |
| `auditor` | Independent model | Review **only** the real diff + rules for bugs/security |

Using **parent → child delegation** (fresh scoped session per role) preserves warm prompt caches *within* each role and prevents context pollution between planning, coding, and auditing.
