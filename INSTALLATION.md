# Install and connect OJAS-Layer

Download the installer for your system from the [installer workflow artifacts](https://github.com/Raghava44u/OJAS-Token-Optimization/actions/workflows/installers.yml). Select a successful run and its matching platform artifact. Native installer builds include the CLI, stdio MCP server and the launcher for the embedded Integrations dashboard. Go is only required to develop or build OJAS-Layer.

| Platform | Package | Open after installation |
|---|---|---|
| macOS (Apple silicon) | OJAS-Layer-macos-arm64.pkg | OJAS-Layer in Applications |
| Windows (x64) | OJAS-Layer-1.0.0-windows-x64-setup.exe | OJAS-Layer in Start |
| Debian or Ubuntu (x64) | OJAS-Layer-linux-amd64.deb | OJAS-Layer in your application menu |

Artifact builds are unsigned unless the release operator configures signing. The macOS packaging script supports a Developer ID application identity, Developer ID installer identity, and a notarytool profile through the OJAS_MAC_APP_IDENTITY, OJAS_MAC_INSTALLER_IDENTITY and OJAS_MAC_NOTARY_PROFILE environment variables. Public releases should use platform signing. Release artifacts and the running local app are separate from a published GitHub Release.

## Connect from the dashboard

1. Open OJAS-Layer. Its launcher starts a local background process and opens Integrations in your default browser. The dashboard and gateway listen on 127.0.0.1:4242.
2. Click **Connect** for a detected client. Setup adds a user-scoped OJAS stdio registration, preserving other servers and settings. It validates the saved registration and runs initialize, ping and tools/list against the configured executable.
3. Click **Test connection** to repeat the probe. **MCP handshake verified** means the configured process answered and exposed all six tools. Your editor may still require trust, tool consent, a fresh session or a reload. The app shows the client-specific next step.
4. Click **Disconnect** to remove a registration created by OJAS setup. Already present or independently edited registrations are preserved. The UI reports a conflict instead of replacing them.

User-scoped detection covers Visual Studio Code, Cursor, Antigravity, OpenAI Codex, Claude Code and Gemini CLI. Codex configuration is applied through its installed CLI. Alternative editor profiles, remote environments and organization-managed config are controlled by the respective client. A user-scoped registration can coexist with a workspace-level registration. Avoid installing OJAS a second time into the same workspace.

## CLI and lifecycle

| Command | Action |
|---|---|
| ojas install | Install a portable OJAS executable for the current user, then run setup |
| ojas setup | Detect clients and let you select which to connect |
| ojas connect vscode codex | Connect the specified clients |
| ojas status | Show configuration and service status without launching clients |
| ojas doctor | Probe the installed MCP server and report client and gateway diagnostics |
| ojas start, stop, restart | Manage the background dashboard and gateway |
| ojas desktop | Start the service as needed and open Integrations |
| ojas analytics | Show local token and cost estimates |
| ojas uninstall | Stop the managed service and remove OJAS-owned registrations |

Native installers provide the application shortcut. On Windows the CLI is located inside the installed application directory. On Unix, a portable per-user CLI install uses ~/.local/bin. The desktop launcher recovers a stopped gateway on next open. Editor MCP clients start their own stdio server when needed and can continue to use it when the gateway is stopped.

Use ojas uninstall before removing the macOS application and packaged CLI or removing the Linux package. Windows program removal invokes this cleanup. Uninstall and reinstall retain local indexes and analytics. OJAS_DATA_DIR sets an alternate data directory for isolated testing. Default is ~/.ojas.

## AI accounts and providers

**MCP-assisted optimization** runs when your coding agent invokes an OJAS tool. Existing GPT, Claude, Gemini, DeepSeek and client-supported models continue using the coding app's account and settings.

**Gateway optimization** runs on API requests explicitly sent to the local OpenAI-compatible gateway. Use it with an API-capable client, the provider's existing credentials, and the model you already use. The gateway supports OpenAI, DeepSeek, Gemini's OpenAI-compatible endpoint, and Ollama. To use a custom OpenAI-compatible upstream, start the gateway with OJAS_COMPATIBLE_BASE_URL set to its API base and send X-OJAS-Provider: custom. Native Anthropic Messages transport is not supported by this gateway. Claude Code can use the MCP tools directly.

A coding app subscription and a provider API account can have separate billing. MCP setup requires no new subscription and does not redirect the editor's model traffic.
