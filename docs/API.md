# OJAS-Layer REST & Gateway API

Base URL: `http://127.0.0.1:4242`

- `GET /api/health` — Service health check.
- `GET /api/overview` — Aggregated token/cost savings and gateway URL.
- `GET /api/repos` — List indexed repositories.
- `POST /api/index` — `{"repo_path": "..."}` — Run initial or incremental AST indexing.
- `POST /api/optimize` — `{"repo_path": "...", "query": "...", "raw_log": "..."}` — Run full Context Firewall pipeline.
- `POST /api/distill` — `{"raw_log": "..."}` — Distill noisy terminal/test logs.
- `POST /api/retrieve` — Retrieve original symbol or raw log artifact.
- `GET /api/analytics` — Token & cost summary.
- `GET /api/history` — Full request history.
- `GET /api/export/csv` — Download CSV analytics report.
- `GET|POST /api/providers` — List or store provider API keys in OS Keychain.
- `POST /api/security/clear` — `{"target": "history|indexes|all"}` — Clear local data.
- `POST /v1/chat/completions` — OpenAI-compatible Local AI Gateway (supports `stream: true`, `X-OJAS-Bypass: true`, and returns `X-OJAS-Tokens-Saved` / `X-OJAS-Reduction-Pct` headers).
