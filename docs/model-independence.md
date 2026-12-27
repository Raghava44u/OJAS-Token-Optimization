# How OJAS reaches an existing coding agent

[Phase 3 live validation and measured limitations](live-validation.md) covers the verified VS Code Copilot path and outstanding host tests.

OJAS runs locally. The host selects the model, signs requests, applies policy and assembles the final context. Registering a tool cannot put OJAS between a host and every provider. Chat, autocomplete, inline edits, background agents and hosted sessions can have different capabilities even under one account.

## Compatibility matrix

These are documented integration points and local adapter tests. Only the Copilot Bash result path has separate live evidence. Other capabilities in this matrix are documented boundaries. Each row assumes a local client with permission to run the relevant tool or hook. Accounts and model choices stay in the host.

| Environment | MCP tools | How optimized context enters the session | Automatic transformation boundary | Actual usage access | Existing authentication |
|---|---|---|---|---|---|
| [VS Code](https://code.visualstudio.com/docs/agent-customization/mcp-servers) | Yes, in a tool-capable agent | Tool results. The standalone extension also copies a task bundle for manual attachment. | [Shared Copilot harness](https://code.visualstudio.com/docs/agent-customization/hooks) can run the Copilot hook below. No general extension proxy for all providers or completions. | [Debug logs](https://code.visualstudio.com/docs/agents/guides/optimize-usage) may show usage to the developer. OJAS receives no counts from MCP. | Preserved |
| [GitHub Copilot CLI](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers) and shared Copilot harness | Yes | Host includes tool results | [postToolUse](https://docs.github.com/en/copilot/reference/hooks-reference) can replace successful text results via modifiedResult. Config-file prompt hooks cannot rewrite arbitrary prompts. | [CLI /usage](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference) can show session totals. No provider meter in this result hook. | Preserved |
| [OpenAI Codex](https://developers.openai.com/codex/mcp) | Yes | MCP results plus optional [UserPromptSubmit](https://developers.openai.com/codex/hooks) source references | Additive only. The hook does not replace the prompt or model request. | [App Server](https://developers.openai.com/codex/app-server) exposes thread/tokenUsage/updated to its connected client. OJAS does not attach to the editor session. | Preserved |
| [Cursor](https://cursor.com/guides/coding-agent-mcp) | Yes | Tool results | Where [postToolUse](https://cursor.com/docs/agent/hooks) exposes MCP payloads and accepts updated_mcp_tool_output, OJAS can replace a single plain text block. Redacted remote tools and other output shapes are skipped. | No verified token pair in the implemented tool path. | Preserved |
| [Google Antigravity](https://antigravity.google/docs/mcp) | Yes | Tool results | Native [PostToolUse](https://antigravity.google/docs/hooks) can replace run_command text via overwriteResult. This is not a portable plugin hook. | [Context window information](https://antigravity.google/docs/learn/context-and-tokens/) does not establish billable input and output for this hook. | Preserved |
| [Claude Code](https://code.claude.com/docs/en/mcp) | Yes | Tool results | [PostToolUse](https://code.claude.com/docs/en/hooks) with updatedToolOutput can replace Bash stdout on supported versions. Other result fields stay intact. | [Status line](https://code.claude.com/docs/en/statusline) can expose usage. OJAS does not replace the user's status line or read transcripts. | Preserved |

## What the code does

1. Setup discovers clients in `internal/onboard` and registers `ojas mcp` over stdio. Use `ojas connect vscode` for VS Code, or `ojas connect copilot` for the separate Copilot CLI. Other client IDs are `codex`, `cursor`, `antigravity` and `claude`. Keep existing trust and consent controls enabled. A handshake verifies tool availability only.
2. A call to `ojas_select_context` reaches `internal/mcp/server.go` and `Engine.Optimize`. Local indexing, dependency scoring, log distillation, source folding and the Base + Delta manifest produce one task bundle. The MCP reply includes the task, source and log once. Set `include_details: true` only for clients needing duplicate structured fields. Use `ojas_retrieve_symbol` and `ojas_retrieve_log` for omissions. A tool call may follow an initial model turn. The host decides what goes into the next request.
3. The VS Code command uses the local daemon's /api/optimize endpoint and clipboard. It does not submit chat. Local hooks and stdio MCP do not require the daemon, a provider key or a separate chat window.
4. An optional hook runs at a documented event. Automatic log compaction only shortens consecutive identical debug, trace or telemetry lines, retaining the line and total occurrence count. Other lines are preserved. Unsupported events and payloads produce an empty object. Structured data, raw source and long prompts are not generically summarized. Use explicit log distillation when stronger filtering is wanted.

## Enabling automatic behavior

Build the current CLI with `go build -o /path/to/ojas ./cmd/ojas`. Use a trusted installed executable on PATH or substitute its absolute path in a template. Merge the appropriate hook entry into existing settings without replacing other registrations. Review commands and tool permissions before enabling them. The templates are optional and separate from MCP registration. Remove only the OJAS hook to disable it.

| Template | Local destination | Conditions |
|---|---|---|
| [Copilot](../integrations/copilot/hooks.json) | .github/hooks/ojas.json | Shared Copilot runtime with camelCase hook inputs. Successful bash, powershell or run_in_terminal text only. |
| [Codex](../integrations/codex/hooks.json) | .codex/hooks.json | Trusted Git root with matching working directory. Adds up to six path and symbol references as developer context. This can increase input. No prompt, source body or session metadata is copied into the hint. |
| [Cursor](../integrations/cursor/hooks.json) | .cursor/hooks.json | Local MCP tool with a single text block. |
| [Antigravity](../integrations/antigravity/hooks.json) | .agents/hooks.json or ~/.gemini/config/hooks.json | Native hooks with run_command output. |
| [Claude Code](../integrations/claude-code/settings.json) | .claude/settings.local.json | Bash results only. Register MCP separately. |

Use local untracked configuration where possible. Repository hooks can also run in hosted environments if committed and permitted. A hosted runtime needs its own installation. No hook installs, authentication changes, transcript collection or model switches are performed by these examples.

## Measurement and the optional API gateway

The dashboard and CSV distinguish estimated original and optimized text, estimated savings and separately reported input and output. Repository estimates compare indexed source against a task bundle. Hook estimates compare eligible text before and after compaction. They cannot establish what a host would have sent, whether a hook replacement was accepted or how much a subscription saved. An undisclosed model uses the local heuristic. An optional model hint changes token counting only. Estimates exclude chat framing, non-text payloads and the MCP envelope.

Only explicitly directed OpenAI-compatible chat completions reach `internal/gateway`. This separate API path does not inherit an editor subscription. It preserves the supplied model ID, message roles, system and developer instructions, tool calls and generation parameters. It does not convert native Anthropic Messages, OpenAI Responses or proprietary IDE traffic. Use X-OJAS-Provider to specify the route explicitly, especially for aliases, Ollama or custom endpoints. Unknown routes require an explicit supported provider. X-OJAS-Bypass skips optimization. Only use the gateway with clients that support this API and authentication format.

Provider-reported prompt and completion counts are recorded only when the API returns them, including supported single-line SSE usage events. OJAS does not force stream options. No report means unavailable. A single reported request cannot verify a counterfactual saving. No billing feed is connected, so actual API cost is unavailable. See the [paired benchmark](optimization-benchmark.md).
