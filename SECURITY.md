# Security Policy

## Local-First Security Architecture
- **No Plaintext Credentials:** Provider API keys are stored via OS-native secure storage (`security` on macOS Keychain, `secret-tool` on Linux, or `0600` locked fallback in `~/.ojas/secrets` when headless).
- **Path Traversal Protection:** All symbol and file retrievals pass through `security.SafeJoin`, resolving symlinks and rejecting any path escaping the repository root.
- **Secret Redaction:** `security.RedactSecrets` masks OpenAI (`sk-`, `sk-proj-`), Anthropic (`sk-ant-`), Google (`AIza`), GitHub (`ghp_`), AWS (`AKIA`), Bearer tokens, and private key blocks before LLM transmission or log persistence.
- **Untrusted Input Handling:** Source code, logs, and retrieved documents are treated as untrusted data.

## Reporting a Vulnerability
Please report security issues privately via GitHub Security Advisories on `Raghava44u/OJAS-Token-Optimization`.
