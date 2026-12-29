# OJAS-Layer Phase 4 Command Optimization Architecture

## 1. Dual-Engine Overview

OJAS-Layer Phase 4 combines two complementary local optimization engines coordinated by the Unified Optimization Router (`internal/router/router.go`):

```text
Developer
  │
  ▼
Existing AI Coding Agent (VS Code Copilot / Cursor / Codex / Antigravity / Claude Code)
  │
  ▼
Supported Host Integration (MCP / PostToolUse Hook / Explicit CLI)
  │
  ▼
OJAS Unified Optimization Router (internal/router)
  ├──► Engine 1: Repository Context Engine (internal/engine, ast, selector, stub, manifest)
  │      └─ AST indexing, symbol map, 1-hop import closure, stub folding, Base + Delta
  │
  └──► Engine 2: Command Output Engine (internal/cmdopt, internal/distiller)
         └─ CLI proxy (`ojas exec`), command detection, Priority 1 & 2 filters,
            structured JSON/JSONL preservation, deduplication, smart truncation,
            optional local raw-output recovery (`ojas recover`)
  │
  ▼
Safety Validation + Fail-Open Guard + Command/Task Analytics (internal/analytics, security)
```

## 2. Command Execution Lifecycle (`ojas exec`)

1. **Structured Parse (`ParseCommand`):** Splits executable, base name, subcommand, and args without shell string concatenation.
2. **Safety & Bypass Check (`ShouldBypass`):** Bypasses interactive REPLs/editors, shell `-c` wrappers, `--json`/`--porcelain`/`-o json` machine-readable flags, and `--verbose`/`-vvv`.
3. **Single Execution (`exec.CommandContext`):** Executes the requested command **exactly once**, capturing `stdout`, `stderr`, and `exit_code` separately.
4. **Filter Selection & Execution:**
   - Structured JSON / JSON Lines → `OptimizeStructured` (compacts whitespace only, never summarizes into prose).
   - Priority 1 & Priority 2 commands → `ApplyBuiltInFilter`.
   - Declarative TOML rules → `ParseTOMLFilters` / `ApplyRule` (project-local configs untrusted until approved).
5. **Fail-Open Guard:** If a filter errors or produces output larger than raw, returns raw output unchanged.
6. **Optional Raw-Output Recovery (`RecoveryStore`):** When `--raw-recovery` is enabled, stores secret-redacted, workspace-isolated raw output under `~/.ojas/recovery/` and returns `[OJAS recovery id: out_...]`.
7. **Unified Analytics (`internal/analytics`):** Records command-level bytes, estimated tokens (`tiktoken-go` / heuristic), latency, bypass/fallback counts, and task-level retry diagnostics.

## 3. Preventing Double Optimization

When `router.Router.Route` runs both Engine 2 (`Command`) and Engine 1 (`RepoPath` + `Query`), it clears `RawLog` before invoking `Engine.Optimize` so Engine 1 does not re-distill output already filtered by Engine 2.
