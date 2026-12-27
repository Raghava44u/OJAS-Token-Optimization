# OJAS-Layer

**Make Every Token Count.**

OJAS-Layer optimizes context locally for your existing coding agent. Your editor keeps its selected model and account. MCP tools run when called, and optional host hooks can transform eligible tool results. See the [platform compatibility matrix](docs/model-independence.md).

## Core Capabilities

- **Initial & Incremental AST Indexing** (`internal/ast`): Parses Go, TypeScript, JavaScript, Python, Java, and Rust locally using SHA-256 + mtime incremental change detection and dependency mapping.
- **AST / Stub Folder** (`internal/stub`): Keeps relevant functions and interfaces verbatim while folding unrelated functions into 1-line signature stubs with on-demand retrieval pointers.
- **Log Distiller** (`internal/distiller`): Strips ANSI escape codes, telemetry/debug noise, and internal runtime stack frames while preserving error assertions, warnings, and `file:line` references.
- **Base + Delta Manifest** (`internal/manifest`): Replaces bloated multi-turn conversation logs with a compact frozen Base manifest, incremental Delta updates, and artifact pointers.
- **Relevant Context Selection & On-Demand Retrieval** (`internal/selector`, `internal/retrieval`): Local graph/error/git-aware ranking with path-traversal-protected on-demand symbol/log retrieval.
- **Token Analytics & Local AI Gateway** (`internal/analytics`, `internal/gateway`): OpenAI-compatible gateway (`127.0.0.1:4242/v1/chat/completions`), streaming support, bypass headers, and CSV/PDF-ready reporting.
- **MCP Server & 12-Screen Dashboard** (`internal/mcp`, `cmd/ojas/web`): Native JSON-RPC 2.0 MCP server (`ojas mcp`) and embedded local web dashboard (`ojas serve`).

## Quick start

1. Download and run the installer for your OS. See [Installation](INSTALLATION.md#install-and-connect-ojas-layer).
2. Open OJAS-Layer from your application launcher. On **Integrations**, click **Connect** for your coding application.
3. Use **Test connection** to verify the OJAS MCP tools. Restart the client session or approve the server if prompted.

To run setup from a terminal, use **ojas setup**. Your coding app keeps its existing AI account and model. The local gateway is a separate, opt-in integration.

See [INSTALLATION.md](INSTALLATION.md), [ARCHITECTURE.md](ARCHITECTURE.md), [INTEGRATIONS.md](INTEGRATIONS.md), [SECURITY.md](SECURITY.md), [PRIVACY.md](PRIVACY.md), and [docs/API.md](docs/API.md).
