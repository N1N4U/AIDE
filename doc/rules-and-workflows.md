# Global & Per-Codespace Rules and Workflow Gates

> Users can define mandatory rules globally (all projects) and per codespace (inside `.ai/rules.md`).  
> Rules are enforced **deterministically by AIDE's backend**—not just hoped for in a system prompt—so **every AI provider** follows them consistently.

## 1. Two Rule Scopes

1. **Global Rules:** `%AppData%\AIDE\rules.md` (and optional `%AppData%\AIDE\workflows.json`)
   - Applies to every codespace by default (coding preferences, commit conventions, security habits, response format).
2. **Per-Codespace Rules:** `<project>/.ai/rules.md` (and optional `<project>/.ai/workflows.json`)
   - Extends or overrides global rules for one specific project.
   - Portable with the `.ai/` folder when moved or exported.

**Precedence:** `Codespace rule > Global rule` (with an option in global rules to mark specific items `locked: true` so projects cannot weaken them).

## 2. Example Rule Workflow (Pipeline Gates)

Users can define ordered workflow stages such as:

```text
research -> plan -> code -> fix -> commit -> build -> list_changes -> list_tests
```

### Example `.ai/rules.md`

```markdown
---
workflow: standard-feature
strict: true
---
# Project Rules

## Always
- Check `.ai/index.toon` and relevant graph node(s) before editing files.
- Never hardcode absolute machine paths inside source or `.ai/`.
- Do not generate/update human `doc/` files unless explicitly requested.

## Required Pipeline
1. research: Inspect relevant nodes + files; summarize findings & risks.
2. plan: List exact files to change and acceptance criteria.
3. code: Implement minimal, focused changes.
4. fix: Run linter/tests and fix any errors introduced.
5. commit: Record checkpoint (and git commit if repo uses Git and user enabled auto-commit).
6. build: Run project build command and report exit status.
7. list_changes: Bullet list of modified/added/deleted files with 1-line summary each.
8. list_tests: Exact manual or automated test steps for the user to verify.
```

## 3. How AIDE Enforces Rules Across *Any* AI

Prompting alone is unreliable—different models forget steps. AIDE combines **two layers**:

### Layer A — Prompt Injection (Compact)
- Active rules are compiled into the **prefix-stable snapshot** (`snapshot.md`) in concise Markdown so every provider/model sees them consistently without repeating boilerplate every turn.
- The active stage (`Current stage: [build]`) is injected clearly when running a gated workflow.

### Layer B — Backend Gate Verification (Deterministic)
Before marking a task/stage **Done**, AIDE's Go backend checks concrete evidence:

| Gate Type | How Backend Verifies It |
| :--- | :--- |
| `research` / `plan` | Verifies structured output section exists (optionally waits for user approval before `code`) |
| `code` | Detects actual file edits via SHA-256 / Git diff |
| `fix` | Checks configured test/lint command exited `0` (or logs failures for next turn) |
| `commit` | Automatically writes Context Git checkpoint; optionally runs `git commit` if enabled |
| `build` | Runs configured build command (e.g., `go build ./...`, `wails3 build`) and checks exit code `0` |
| `list_changes` | Auto-generated/verified from real backend diff list (no hallucinated files!) |
| `list_tests` | Verifies response contains a test checklist block |

If a required gate fails or is skipped, AIDE marks the thread **`gate_failed: <stage>`**, shows exactly what's missing, and can automatically ask the active (or fixer) agent to complete just that missing gate.

## 4. Per-Stage Role Routing (Optional)

Workflow stages pair cleanly with role-based model routing (see [providers-and-routing.md](./providers-and-routing.md)):
- `research` / `plan` → High-reasoning model
- `code` / `fix` → Fast/cheap model executing against the approved plan
- `audit` / `security` → Independent reviewer model inspecting only the diff + rules
- `build` / `commit` / `list_changes` → Handled deterministically by Go backend (0 tokens!)
