# Integrations Guide

## 1. Visual Studio Code
Source: `integrations/vscode/`
- Connects to `http://127.0.0.1:4242`.
- Commands: `OJAS: Index Workspace`, `OJAS: Optimize Task Context`, `OJAS: Open Analytics Dashboard`.
- Package VSIX: `cd integrations/vscode && npm install && npm run compile && npm run package`.

## 2. Cursor
Source: `integrations/cursor/mcp.json` and `integrations/cursor/.cursorrules`
- Automatic: MCP tool discovery when `ojas mcp` is registered in `.cursor/mcp.json`.
- Agent-invoked: Cursor calls `ojas_select_context`, `ojas_distill_log`, and `ojas_retrieve_symbol` per `.cursorrules`.

## 3. Google Antigravity
Source: `integrations/antigravity/mcp_config.json`
- Register `ojas mcp` as an MCP server in Antigravity to expose repository indexing, context selection, log distillation, and on-demand symbol/log retrieval.

## 4. Claude Code
Source: `integrations/claude-code/settings.json`
- Uses MCP (`ojas mcp`) for context selection and retrieval, plus `UserPromptSubmit` lifecycle hook for usage tracking.
- Note: Claude Code hooks cannot arbitrarily rewrite every internal part of the final Anthropic API request; use the MCP tools or OJAS Local Gateway (`ANTHROPIC_BASE_URL` / OpenAI-compatible gateway) for full request optimization.

## 5. DeepSeek, Gemini, OpenAI & Local Models
Point any OpenAI-compatible client to `http://127.0.0.1:4242/v1/chat/completions` and pass `X-OJAS-Provider: openai|deepseek|gemini|ollama` (or auto-detect by model name).
