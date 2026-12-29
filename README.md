# OJAS-Layer

**Make Every Token Count.**

OJAS-Layer is a local-first, model-independent token optimization platform for AI coding agents. It combines **Repository Context Optimization (Engine 1)** and **Command Output Optimization (Engine 2)** under a unified Go router while preserving your existing editor, selected AI model, account, and subscription. See the [platform compatibility matrix](docs/model-independence.md).

---

## Dual-Engine Architecture

### Engine 1 — Repository Context Optimization
- **Initial & Incremental AST Indexing** (`internal/ast`): Parses Go, TypeScript, JavaScript, Python, Java, and Rust locally using SHA-256 + mtime incremental change detection and dependency mapping.
- **Every-File Symbol Map & 1-Hop Import Closure** (`internal/manifest`, `internal/selector`): Covers every indexed file's key symbols compactly without dumping whole files, and automatically pulls in direct 1-hop local imported files as stubs so dependencies are not missed.
- **AST / Stub Folder** (`internal/stub`): Keeps relevant functions and interfaces verbatim while folding unrelated functions into 1-line signature stubs with on-demand retrieval pointers (`ojas_retrieve_symbol`).
- **Base + Delta Manifest** (`internal/manifest`): Replaces bloated multi-turn conversation logs with a compact frozen Base manifest, incremental Delta updates, and artifact pointers.

### Engine 2 — Command Output Optimization (Phase 4)
- **Dedicated CLI Proxy** (`ojas exec -- <cmd>`, `ojas bypass -- <cmd>` in `internal/cmdopt`): Executes the requested command **exactly once** without shell concatenation, preserving exit codes, `stdout`/`stderr` separation, and interactive/machine-readable bypass rules.
- **Command-Specific Filters**:
  - **Priority 1:** `git` (`status`, `diff`, `log`, `show`, `branch`), `go` (`test`, `build`, `vet`, `list`), `npm`/`pnpm`/`yarn`/`tsc`/`eslint`/`jest`/`vitest`, `pytest`/`pip`/`ruff`/`mypy`, `ls`/`tree`/`grep`/`rg`/`find`, `docker` (`ps`, `images`, `logs`, `compose`).
  - **Priority 2:** `kubectl`, `cargo`, `gh`, `terraform`/`tofu`, `helm`, `playwright`, `mvn`, `gradle`/`gradlew`, `dotnet`.
- **Advanced Log Compression & Smart Truncation** (`internal/cmdopt`, `internal/distiller`): Strips ANSI escape codes and progress redraws, collapses consecutive repeated lines (with timestamp normalization and exact repeat counts), preserves schema-valid JSON/JSONL, and prioritizes errors, warnings, assertions, and `file:line` references.
- **Declarative TOML Filter Registry** (`ojas filters list|inspect|test`): Supports inspecting and testing built-in filters and loading project-local TOML rules (untrusted until explicitly approved; cannot disable error/warning preservation).
- **Secure Raw-Output Recovery** (`ojas recover <output-id>`): Optional, workspace-isolated, size/TTL-bounded local storage (`~/.ojas/recovery/`) with automatic secret redaction so agents can inspect omitted lines or error-only slices without rerunning commands.

### Unified Router, Analytics, MCP & Dashboard
- **Unified Optimization Router** (`internal/router`): Coordinates Engine 1 and Engine 2 for combined repo + command workflows while preventing double compression and duplicate analytics.
- **Command-Level & Task-Level Analytics** (`internal/analytics`): Uses `tiktoken-go` + heuristic estimation (kept separate from `provider_reported_input_tokens`) and detects retry loops, repeated tool calls, and net token regressions.
- **MCP Server (9 Tools)** (`internal/mcp`): Stdio JSON-RPC 2.0 server exposing `ojas_index_repo`, `ojas_select_context`, `ojas_distill_log`, `ojas_retrieve_symbol`, `ojas_retrieve_log`, `ojas_get_analytics`, `ojas_optimize_command_output`, `ojas_list_filters`, and `ojas_recover_output`.
- **14-Screen Local Dashboard & Optional Gateway** (`internal/server`, `cmd/ojas/web`, `internal/gateway`): Embedded local web UI (`ojas serve`) with Overview, Repository Management, AST Indexing, Integrations, Command Optimization, Task Analytics, History, and Local Settings, plus an optional OpenAI-compatible gateway (`127.0.0.1:4242/v1/chat/completions`).

---

## Download & Quick Start

1. **Download the installer for your OS** from [GitHub Releases](https://github.com/Raghava44u/OJAS-Token-Optimization/releases/latest) *(no Go required)*:
   - **Windows (x64):** `OJAS-Layer-<version>-windows-x64-setup.exe` *(automatically adds `ojas` to your User `PATH`)*
   - **macOS (Apple Silicon):** `OJAS-Layer-macos-arm64.pkg` *(installs to `/usr/local/bin/ojas`)*
   - **Linux (x64):** `OJAS-Layer-linux-amd64.deb` *(installs to `/usr/bin/ojas`)*
2. **Open a new Command Prompt / PowerShell / Terminal** and run:
   ```sh
   ojas --help      # Show all available commands
   ojas setup       # Auto-detect editors and connect OJAS MCP
   ojas status      # Show connected clients and gateway status
   ojas doctor      # Test MCP handshake and diagnose setup
   ```
3. Reload your editor window (or start a fresh chat session). Your existing AI account and model stay unchanged.

---

## CLI Command Reference

| Command | Description |
|---|---|
| `ojas --help` | Show all commands and flags |
| `ojas install [clients...]` | Install the CLI for the current user and run setup |
| `ojas setup [clients...]` | Auto-detect and connect local coding environments |
| `ojas connect <clients...>` | Connect specific clients (e.g. `ojas connect vscode cursor antigravity codex claude`) |
| `ojas disconnect <clients...>` | Remove only OJAS-managed registrations |
| `ojas exec [--raw-recovery] [--filter <name>] -- <cmd>` | Execute a command once and optimize stdout/stderr safely |
| `ojas bypass -- <cmd>` | Execute a command once without output filtering |
| `ojas recover <output-id> [--start N] [--end M] [--errors]` | Recover stored raw command output locally |
| `ojas filters list \| inspect <name> \| test <name>` | List, inspect, and test command-output filters |
| `ojas analytics [savings \| commands \| task \| session]` | Show local token, command, and task analytics |
| `ojas status` | Show client setup and gateway status |
| `ojas doctor` | Test the MCP handshake and show diagnostics |
| `ojas index <repo_path>` | Index or incrementally update a repository |
| `ojas optimize --repo <p> --query <q> --format text` | Output compact `SYMBOL_MAP` + folded relevant code + 1-hop imports (default JSON is compact; pass `--include-details` for verbose fields) |
| `ojas distill <log_file>` | Distill noisy terminal/test logs |
| `ojas mcp` | Start MCP server over stdio |
| `ojas hook <client>` | Process one supported host hook via stdio |
| `ojas start \| stop \| restart` | Manage the local background dashboard and gateway |
| `ojas desktop` | Start the service if needed and open the Integrations dashboard |
| `ojas uninstall` | Stop the gateway and disconnect managed clients |
| `ojas version` | Print version |

---

## Phase 4 Documentation

- [Command Optimization Architecture](docs/command-optimization-architecture.md)
- [Command Filter Reference](docs/command-filter-reference.md)
- [Command Optimization Benchmarks](docs/command-optimization-benchmarks.md)
- [Security & Safety](docs/security-and-safety.md)
- [RTK Technical Analysis](docs/rtk-technical-analysis.md)
- [Phase 4 Implementation Report](docs/phase4-implementation-report.md)
- [Installation](INSTALLATION.md), [Architecture](ARCHITECTURE.md), [Integrations](INTEGRATIONS.md), [Security](SECURITY.md), [Privacy](PRIVACY.md), and [API Reference](docs/API.md)
