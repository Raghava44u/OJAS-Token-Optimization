# RTK (Rust Token Killer) Technical Analysis & OJAS-Layer Comparison

**Reference Repository:** `https://github.com/rtk-ai/rtk.git`  
**Commit Studied:** `71ee8894753c3069f1d7170af8018e20cae2e998` (version `0.49.0`)  
**Study Date:** 2026-12-29  
**Study Method:** Source inspection only (RTK was not installed or executed globally on this machine).

---

## 1. Licensing & Legal Boundaries

Inspecting `Cargo.toml`, `LICENSE`, `engine/LICENSE`, and `proxy/LICENSE` in `rtk-ai/rtk` reveals a critical **dual-license architecture**:

| Component | Path | License | Implications for OJAS-Layer |
|---|---|---|---|
| CLI & Hooks | `src/`, `hooks/`, `text/` | **Apache-2.0** | Permissive; however OJAS implements all functionality independently in Go. |
| Compression Engine | `engine/` (`rtk-engine`) | **BUSL-1.1** (Change Date: `2030-09-09` → Apache-2.0) | Additional Use Grant only covers `rtk` and `rtk-proxy` distributed by RTK AI Labs; prohibits offering as a third-party product/service. **No code or logic copied.** |
| LLM Proxy Daemon | `proxy/` (`rtk-proxy`) | **BUSL-1.1** | Separate workspace; keeps `tokio`/`axum` and BUSL-1.1 out of the CLI crate. **Not reused.** |

**Policy:** OJAS-Layer does **not** copy, translate, or link any RTK source code. All Phase 4 command-output optimization capabilities in OJAS are independently designed and implemented in Go on top of OJAS's existing `internal/distiller`, `internal/analytics`, `internal/security`, `internal/mcp`, and `internal/engine` packages.

---

## 2. RTK Architecture Overview

RTK is structured around a six-phase command proxy lifecycle (`docs/contributing/ARCHITECTURE.md`, `src/main.rs`, `src/core/runner.rs`):

1. **Parse:** `clap` parses CLI subcommands (`Commands` enum in `src/main.rs`), global verbosity flags (`-v`, `-vv`, `-vvv`), and command arguments.
2. **Route:** Dispatches to ecosystem-specific filter modules in `src/cmds/` (`git`, `go`, `js`, `python`, `rust`, `dotnet`, `cloud`, `system`, `php`, `ruby`, `jvm`, `scala`).
3. **Execute:** Spawns the underlying command via `std::process::Command` (`src/core/runner.rs`), capturing `stdout`, `stderr`, and exit status.
4. **Filter:** Applies either a dedicated Rust parser/formatter or the 8-stage TOML filter pipeline (`src/core/toml_filter.rs`).
5. **Print / Guard:** `emit_guarded` / `guarded_output` (`src/core/runner.rs`) compares the filtered output + recovery hint against the raw output and falls back to raw if filtering would cost more tokens/bytes.
6. **Track:** Records `input_tokens` (`bytes / 4`), `output_tokens`, `savings_pct`, and execution time in SQLite (`src/core/tracking.rs`).

---

## 3. Technique-by-Technique Technical Analysis

### 3.1 CLI Proxy & Command Routing
- **Problem Solved:** Intercepts noisy developer CLI commands and returns compact output without changing the caller's workflow.
- **RTK Implementation:** `src/main.rs` routes subcommands (`rtk git ...`, `rtk go ...`) and provides `rtk proxy <cmd>` / `rtk bypass <cmd>` for unfiltered execution with tracking.
- **Files/Functions:** `src/main.rs`, `src/core/runner.rs`, `src/core/classify.rs`, `src/core/arg_tokenizer.rs`.
- **Pros/Cons:** Fast startup (<10ms target in Rust); however, maintaining 40+ top-level subcommand grammars increases parser surface area.
- **Edge Cases:** Interactive commands, machine-readable flags (`--json`, `--porcelain`), shell pipelines, and ambiguous arguments.
- **OJAS Go Implementation:** `ojas exec -- <cmd> [args...]` and `ojas bypass -- <cmd> [args...]` in `internal/cmdopt` (`ParseCommand`, `ShouldBypass`, `Execute`) using `exec.CommandContext` directly (no shell string concatenation).
- **Existing OJAS Status:** OJAS previously had `ojas distill <log_file>` and `ojas hook <host>`, but no `exec` proxy.

### 3.2 Output Guard & Fail-Open Execution
- **Problem Solved:** Prevents compression from accidentally *increasing* token count on short outputs or hiding failures on filter errors.
- **RTK Implementation:** `emit_guarded` and `guarded_output` in `src/core/runner.rs` weigh `terminated(with_hint(filtered, hint))` against `terminated(raw)` and emit `raw` if filtered is larger.
- **Pros/Cons:** Guarantees compression never inflates short outputs; simple and deterministic.
- **Edge Cases:** Empty output, trailing newline differences, stderr-only failures.
- **OJAS Go Implementation:** `internal/cmdopt/executor.go` preserves exit code, separates stdout/stderr, falls back to raw on filter error or when `optimizedBytes >= rawBytes` (and `optimizedTokens >= rawTokens`), and never reruns commands.
- **Existing OJAS Status:** `internal/distiller/repeats.go` (`CompactRepeats`) already has a length guard (`if out.Len() >= len(s) { return s }`); Phase 4 extends this to all command filters.

### 3.3 Declarative TOML Filter Pipeline
- **Problem Solved:** Allows adding filters for new CLI tools without recompiling the binary.
- **RTK Implementation:** `src/core/toml_filter.rs` implements an 8-stage pipeline (`strip_ansi`, `replace`, `match_output` with `unless`, `strip_lines_matching`, `keep_lines_matching`, `truncate_lines_at`, `head_lines`, `tail_lines`, `max_lines`, `on_empty`) with lookup priority `.rtk/filters.toml` → `~/.config/rtk/filters.toml` → built-in `src/filters/*.toml`.
- **Pros/Cons:** Highly extensible; inline `[[tests.<name>]]` enables self-testing. Risk: untrusted repo-local `.rtk/filters.toml` could hide errors or alter output if not gated.
- **Edge Cases:** Regex performance on large outputs, `match_output` short-circuiting when errors are present (mitigated by `unless`).
- **OJAS Go Implementation:** `internal/cmdopt/declarative.go` implements a zero-dependency Go TOML filter registry with built-in filters, `ojas filters list|inspect|test`, and **untrusted project-local config gating** (project filters are ignored/flagged unless explicitly approved, and cannot disable error/warning preservation).
- **Existing OJAS Status:** New capability in Phase 4.

### 3.4 Raw-Output Recovery (Recall / Tee)
- **Problem Solved:** Allows an AI agent to inspect omitted lines after aggressive compression without re-running the command.
- **RTK Implementation:** `src/core/retriever.rs` stores gzip-compressed output in SQLite (`recall.db`) keyed by a 16-hex SHA-256 prefix of `command + \0 + content`, bounded by `max_entry_bytes` (10MB), `max_entries` (200), and `retention_days` (30). Legacy `tee.rs` writes `.log` files.
- **Pros/Cons:** Content-addressed deduplication and bounded storage; SQLite adds a C/bundled dependency in Rust.
- **Edge Cases:** Sensitive secrets in stored raw output, cross-workspace leakage, unbounded disk growth.
- **OJAS Go Implementation:** `internal/cmdopt/recovery.go` implements optional, workspace-isolated, size/count/TTL-bounded local recovery (`~/.ojas/recovery/`), secret-redacted on retrieval via `security.RedactSecrets`, exposed via `ojas recover <id>` and MCP `ojas_recover_output`. Disabled by default when sensitive mode is active.
- **Existing OJAS Status:** OJAS already has `internal/retrieval/retrieval.go` (`RetrieveLog`) and `internal/security/security.go` (`SafeJoin`, `RedactSecrets`).

### 3.5 PreToolUse Command Rewriting & Hook Integrity
- **Problem Solved:** Automatically routes agent shell commands through the optimizer without manual invocation.
- **RTK Implementation:** `src/hooks/rewrite_cmd.rs`, `decision.rs`, `permissions.rs` rewrite eligible commands in PreToolUse hooks while deferring to host `allow`/`ask`/`deny` rules. `src/hooks/integrity.rs` stores a SHA-256 `.rtk-hook.sha256` sidecar to detect hook tampering (SA-2025-RTK-001).
- **Pros/Cons:** Seamless UX where supported; however, not all hosts support PreToolUse command rewriting, and auto-allowing rewritten commands carries security risk if rules are misparsed.
- **Edge Cases:** Chained commands (`&&`, `|`, `;`), redirects, subshells, quoted arguments, host permission mismatches.
- **OJAS Go Implementation:** OJAS already uses **PostToolUse** hooks (`cmd/ojas/hook.go`) for Claude Code, GitHub Copilot, Antigravity, and Cursor, and `UserPromptSubmit` for Codex, intentionally avoiding permission-decision overrides (`// Never echo the hook envelope, request a permission decision`). Phase 4 extends `cmd/ojas/hook.go` to route eligible command outputs through Engine 2 conservatively and documents PreToolUse templates as opt-in only.
- **Existing OJAS Status:** Implemented in Phase 3 (`cmd/ojas/hook.go`).

### 3.6 Analytics & Token Estimation
- **Problem Solved:** Quantifies output reduction across commands and sessions.
- **RTK Implementation:** `src/core/tracking.rs` stores records in SQLite `tracking.db` using `bytes / 4` estimation (no tokenizer). `proxy/` tracks actual provider usage separately.
- **Pros/Cons:** Zero-dependency fast estimation; `bytes / 4` is approximate and does not measure whether compression caused extra agent retries (which can *increase* total task tokens).
- **Edge Cases:** Multi-turn retry inflation, cache invalidation.
- **OJAS Go Implementation:** OJAS already uses `tiktoken-go` + heuristic fallback (`analytics.EstimatePair`) in `internal/analytics/analytics.go` and separates `estimated_context` from `provider_reported_input_tokens`. Phase 4 adds command-level and task-level analytics (detecting retries, repeated tool calls, and net token increases).
- **Existing OJAS Status:** `internal/analytics/analytics.go` already exists and is extended in Phase 4.

### 3.7 Prompt-Cache Preservation & Optional Proxy
- **Problem Solved:** Avoids breaking provider prompt caches by keeping system prompts and earlier turns byte-stable.
- **RTK Implementation:** `proxy/src/pipeline/cache_align.rs` (BUSL-1.1) aligns messages in the HTTP proxy daemon.
- **OJAS Go Implementation:** OJAS's `internal/gateway/gateway.go` already acts as an optional local OpenAI-compatible gateway, while MCP and hooks preserve host prompt prefixes by operating only on tool outputs and on-demand tool calls.

---

## 4. Feature Comparison: RTK vs. OJAS-Layer (Phase 4)

| Capability | RTK (`0.49.0`) | OJAS-Layer (Phase 4) |
|---|---|---|
| **Primary Language** | Rust | Go (`go 1.24`) |
| **Repository AST & Symbol Map** | No | **Yes** (`internal/ast`, `internal/stub`, `internal/selector`) |
| **Import Closure & Dependency Graph** | No | **Yes** (`internal/selector/architecture.go`) |
| **Base + Delta Context Manifests** | No | **Yes** (`internal/manifest`) |
| **CLI Proxy (`exec` / `bypass`)** | Yes (`rtk <cmd>`, `rtk bypass`) | **Yes** (`ojas exec -- <cmd>`, `ojas bypass -- <cmd>`) |
| **Command-Specific Filters** | 40+ Rust modules + TOML | **Yes** (Priority 1 & 2 Go parsers + declarative TOML registry) |
| **Log Compression & Deduplication** | Yes (`engine/`, BUSL-1.1) | **Yes** (Independent Go `internal/distiller` + `internal/cmdopt/dedup.go`) |
| **Raw-Output Recovery** | Yes (`rtk recall`, SQLite/tee) | **Yes** (`ojas recover`, workspace-isolated, secret-redacted) |
| **Token Estimation** | `bytes / 4` only | **`tiktoken-go` + heuristic** (`analytics.EstimatePair`) |
| **Task-Level Retry Detection** | Partial (`discover` / `learn`) | **Yes** (Tracks retries, repeated calls, net token regressions) |
| **MCP Server** | No | **Yes** (Stdio JSON-RPC 2.0 with 9 tools) |
| **Web Dashboard & Gateway** | TUI (`ratatui`) + separate `proxy/` | **Yes** (Embedded web UI + REST API + optional gateway) |
| **License** | Mixed Apache-2.0 + BUSL-1.1 | **Unified project license (no BUSL-1.1 dependencies)** |

---

## 5. Limitations & Non-Goals

- **No Direct RTK Execution:** RTK was not installed or executed on this company-managed MacBook; all behavioral comparisons are derived from source inspection.
- **No Universal Automatic Interception:** Host editors (VS Code Copilot, Cursor, Codex, Antigravity, Claude Code) differ in hook capabilities; OJAS never claims automatic interception where a host does not support it.
- **Command Coverage Scope:** Priority 1 commands (`git`, `go`, `npm`/`pnpm`/`yarn`/`tsc`/`eslint`/`jest`/`vitest`, `pytest`/`pip`/`ruff`/`mypy`, `ls`/`tree`/`grep`/`rg`/`find`, `docker`) and selected Priority 2 commands (`kubectl`, `cargo`, `gh`, `terraform`, `helm`, `playwright`, `mvn`, `gradle`, `dotnet`) are implemented incrementally with explicit fallback to raw output for unsupported flags or formats.
