# OJAS-Layer

**Make Every Token Count.**

OJAS-Layer is a local-first, cross-platform AI context optimization platform positioned between your coding environment (VS Code, Cursor, Google Antigravity, Claude Code, custom agents) and your AI provider (OpenAI, Anthropic, Google Gemini, DeepSeek, local models).

## Core Capabilities

- **Initial & Incremental AST Indexing** (`internal/ast`): Parses Go, TypeScript, JavaScript, Python, Java, and Rust locally using SHA-256 + mtime incremental change detection and dependency mapping.
- **AST / Stub Folder** (`internal/stub`): Keeps relevant functions and interfaces verbatim while folding unrelated functions into 1-line signature stubs with on-demand retrieval pointers.
- **Log Distiller** (`internal/distiller`): Strips ANSI escape codes, telemetry/debug noise, and internal runtime stack frames while preserving error assertions, warnings, and `file:line` references.
- **Base + Delta Manifest** (`internal/manifest`): Replaces bloated multi-turn conversation logs with a compact frozen Base manifest, incremental Delta updates, and artifact pointers.
- **Relevant Context Selection & On-Demand Retrieval** (`internal/selector`, `internal/retrieval`): Local graph/error/git-aware ranking with path-traversal-protected on-demand symbol/log retrieval.
- **Token Analytics & Local AI Gateway** (`internal/analytics`, `internal/gateway`): OpenAI-compatible gateway (`127.0.0.1:4242/v1/chat/completions`), streaming support, bypass headers, and CSV/PDF-ready reporting.
- **MCP Server & 12-Screen Dashboard** (`internal/mcp`, `cmd/ojas/web`): Native JSON-RPC 2.0 MCP server (`ojas mcp`) and embedded local web dashboard (`ojas serve`).

## Quick Start

```bash
go build -o ojas ./cmd/ojas
./ojas serve
# Open http://127.0.0.1:4242
```

See [INSTALLATION.md](INSTALLATION.md), [ARCHITECTURE.md](ARCHITECTURE.md), [INTEGRATIONS.md](INTEGRATIONS.md), [SECURITY.md](SECURITY.md), [PRIVACY.md](PRIVACY.md), and [docs/API.md](docs/API.md).
