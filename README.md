# OJAS-Layer

**Make Every Token Count.**

OJAS-Layer optimizes context locally for your existing coding agent. Your editor keeps its selected model and account. MCP tools run when called, and optional host hooks can transform eligible tool results. See the [platform compatibility matrix](docs/model-independence.md).

## Core Capabilities

- **Initial & Incremental AST Indexing** (`internal/ast`): Parses Go, TypeScript, JavaScript, Python, Java, and Rust locally using SHA-256 + mtime incremental change detection and dependency mapping.
- **Every-File Symbol Map & 1-Hop Import Closure** (`internal/manifest`, `internal/selector`): Covers every indexed file's key symbols compactly without dumping whole files, and automatically pulls in direct 1-hop local imported files as stubs so dependencies are not missed.
- **AST / Stub Folder** (`internal/stub`): Keeps relevant functions and interfaces verbatim while folding unrelated functions into 1-line signature stubs with on-demand retrieval pointers.
- **Log Distiller & Repeat Compactor** (`internal/distiller`): Strips ANSI escape codes, telemetry/debug noise, and internal runtime stack frames while preserving error assertions, warnings, and `file:line` references. Conservative automatic hooks collapse consecutive identical `debug`/`trace`/`telemetry`/`info`/`warn`/`log` lines with exact counts.
- **Base + Delta Manifest** (`internal/manifest`): Replaces bloated multi-turn conversation logs with a compact frozen Base manifest, incremental Delta updates, and artifact pointers.
- **Token Analytics & Local AI Gateway** (`internal/analytics`, `internal/gateway`): OpenAI-compatible gateway (`127.0.0.1:4242/v1/chat/completions`), streaming support, bypass headers, honest signed delta reporting (`raw_delta_tokens` / `increased_tokens`), and CSV/PDF-ready reporting.
- **MCP Server & 12-Screen Dashboard** (`internal/mcp`, `cmd/ojas/web`): Native JSON-RPC 2.0 MCP server (`ojas mcp`) and embedded local web dashboard (`ojas serve`).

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

## CLI Command Reference

| Command | Description |
|---|---|
| `ojas --help` | Show all commands and flags |
| `ojas install [clients...]` | Install the CLI for the current user and run setup |
| `ojas setup [clients...]` | Auto-detect and connect local coding environments |
| `ojas connect <clients...>` | Connect specific clients (e.g. `ojas connect vscode cursor antigravity codex claude`) |
| `ojas disconnect <clients...>` | Remove only OJAS-managed registrations |
| `ojas status` | Show client setup and gateway status |
| `ojas doctor` | Test the MCP handshake and show diagnostics |
| `ojas index <repo_path>` | Index or incrementally update a repository |
| `ojas optimize --repo <p> --query <q> --format text` | Output compact `SYMBOL_MAP` + folded relevant code + 1-hop imports (default JSON is compact; pass `--include-details` for verbose fields) |
| `ojas distill <log_file>` | Distill noisy terminal/test logs |
| `ojas mcp` | Start MCP server over stdio |
| `ojas hook <client>` | Process one supported host hook via stdio |
| `ojas start \| stop \| restart` | Manage the local background dashboard and gateway |
| `ojas desktop` | Start the service if needed and open the Integrations dashboard |
| `ojas analytics` | Show local context estimates and reported usage |
| `ojas uninstall` | Stop the gateway and disconnect managed clients |
| `ojas version` | Print version |

See [INSTALLATION.md](INSTALLATION.md), [ARCHITECTURE.md](ARCHITECTURE.md), [INTEGRATIONS.md](INTEGRATIONS.md), [SECURITY.md](SECURITY.md), [PRIVACY.md](PRIVACY.md), and [docs/API.md](docs/API.md).
