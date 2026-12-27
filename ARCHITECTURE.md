# OJAS-Layer Architecture

```
Developer Environment (VS Code / Cursor / Antigravity / Claude Code / Custom)
        │
        ├── MCP (stdio: `ojas mcp`) ─────────┐
        └── HTTP / OpenAI Gateway (:4242) ───┤
                                             ▼
                               ┌───────────────────────────┐
                               │    OJAS-Layer Engine      │
                               │  1. AST & Incr. Indexer   │
                               │  2. Relevant Selector     │
                               │  3. AST / Stub Folder     │
                               │  4. Log Distiller         │
                               │  5. Base+Delta Manifest   │
                               │  6. On-Demand Retrieval   │
                               │  7. Secret Redactor       │
                               └─────────────┬─────────────┘
                                             │
                  ┌──────────────────────────┼──────────────────────────┐
                  ▼                          ▼                          ▼
        Token Analytics Store      Local Gateway Proxy        12-Screen Dashboard
       (~/.ojas/analytics.jsonl)   (OpenAI/Claude/Gemini/     (Embedded Web UI)
                                    DeepSeek/Ollama)
```
