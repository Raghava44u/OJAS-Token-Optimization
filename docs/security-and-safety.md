# OJAS-Layer Security & Safety Architecture

## 1. Command Execution Safety (`ojas exec`)
- **No Shell Concatenation:** `ParseCommand` and `Execute` invoke `exec.CommandContext(ctx, spec.Executable, spec.Args...)` directly with structured arguments.
- **Single Execution Guarantee:** Every command executes **exactly once**. OJAS never reruns a command to recover raw output or retry failures.
- **Exit Code & Stream Separation:** Original exit codes, `stdout`, and `stderr` are preserved.
- **Fail-Open Behavior:** If a filter errors, encounters unsupported flags, or produces output larger than the raw output, OJAS returns the original output unchanged.

## 2. Declarative Filter Security
- **Untrusted Project Configs:** Project-local TOML filter files default to `Trusted: false` and are rejected by `ApplyRule` unless explicitly approved.
- **Immutable Safety Policies:** Even approved declarative filters cannot disable `PreserveErrors`, `PreserveWarnings`, or `PreserveFileLines`. Actionable error/warning lines bypass `strip_lines_matching`.
- **No Arbitrary Code Execution:** Declarative filters only support regex/line/truncation rules.

## 3. Raw-Output Recovery (`ojas recover`)
- **Opt-In:** Raw output is only persisted when `--raw-recovery` is explicitly enabled.
- **Workspace Isolation:** Each entry stores a SHA-256 hash of the absolute workspace path; cross-workspace retrieval is denied.
- **Path Traversal Protection:** `RecoveryStore.Recover` validates `out_` IDs and resolves paths via `security.SafeJoin`.
- **Secret Redaction:** `security.RedactSecrets` masks API keys, bearer tokens, and private keys before storage and on retrieval.
- **Bounded Storage:** Default limits of 200 entries, 2 MB per entry, and 7-day TTL with automatic pruning.

## 4. Company-Managed Device & Host Integration Boundaries
- OJAS does **not** install global binaries, modify system settings, extract host authentication tokens, or activate editor hooks automatically.
- MCP tools (`ojas_optimize_command_output`, `ojas_list_filters`, `ojas_recover_output`) do **not** expose an unrestricted shell execution tool.
