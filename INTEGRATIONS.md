# Integrations guide

[Phase 3 live validation and measured limitations](docs/live-validation.md) covers the verified VS Code Copilot path and outstanding host tests.

See the [model independence audit, platform matrix and opt-in hooks](docs/model-independence.md). MCP and local hooks require no additional provider key.

Open OJAS-Layer and choose **Integrations**, or use **ojas setup**. The application detects supported clients, writes the user-scoped registration, and verifies the local stdio transport and tools. Use **Disconnect** for an entry created by this installation.

| Client | Connection behavior |
|---|---|
| Visual Studio Code | OJAS writes the editor's user MCP configuration. Start or trust the server if requested. |
| GitHub Copilot CLI | OJAS registers a local MCP server in the CLI user configuration. Check /mcp. |
| Cursor | OJAS writes the global Cursor MCP configuration. Review the entry in Tools & MCP. |
| Google Antigravity | OJAS detects the current global config or an existing legacy config. Refresh the MCP Servers panel. |
| OpenAI Codex | OJAS registers the server using the installed Codex CLI. Start a new session or reload the editor if needed. |
| Claude Code | OJAS writes the user MCP entry. Use /mcp in Claude Code to check availability. |
| Gemini CLI | OJAS writes the user settings MCP entry. Use /mcp in Gemini CLI to check availability. |

See [Installation](INSTALLATION.md) for gateway and provider setup. MCP tools are invoked by the client and require no model traffic redirection. A configured gateway only processes API requests deliberately sent to it. The examples under integrations/ are for maintainers and custom integration scenarios.

## Phase 4 Command Optimization & Model-Independent Boundaries

- **Explicit CLI Proxy:** Use `ojas exec -- <command>` or `ojas bypass -- <command>` in any terminal or agent shell tool when automatic host hooks are unavailable.
- **MCP Tools:** `ojas_optimize_command_output`, `ojas_list_filters`, and `ojas_recover_output` run on demand over stdio without executing arbitrary shell commands or modifying host permissions.
- **Host Preservations:** All integrations preserve the user's selected model, existing subscription, system instructions, and host approval prompts.
