# Phase 3 · Live integration validation

27 December 2026 · macOS · ojas-optimization · 7915cad plus the existing working tree

**One live result was verified.** The shared GitHub Copilot runtime inside VS Code replaced a Bash result and the subsequent model answer contained the OJAS-only repeat annotation. No other tested path demonstrated automatic model-visible optimization. This was a small controlled diagnostic task. It does not certify other models, hosts, tools, or general subscription savings.

## Installed environments and observations

| Host | Registration and lifecycle | What the live evidence establishes |
|---|---|---|
| VS Code 1.149.0 and GitHub Copilot | Bundled copilot 0.77.0, session runtime 1.0.116. VS Code opened an isolated workspace and submitted fresh agent chats. Local .github/hooks/ojas.json registered postToolUse in the candidate arms. | Verified automatic Bash result replacement. Auto selected mai-code-2-flash throughout. Each observed automatic routing event listed one available model. This does not enumerate the entire interactive picker. |
| VS Code with OpenAI Codex 26.51218.51550 | The extension was installed and its executable was active in VS Code. The connected OJAS MCP distillation tool was explicitly invoked in this session. No OJAS UserPromptSubmit hook was present in the original workspace or standard user hook file. | The explicit tool returned the failure line. No automatic editor hook, paired editor requests, picker state or provider counts were verified. The separate bundled CLI check below cannot stand in for the editor. |
| Cursor family · Claude, Gemini, GPT, Grok | The running Cursor executable belonged to Grok Build 3.35.11 under Cursor's bundle ID. No OJAS registration was found in the inspected Cursor hook or MCP locations. | All four requested families remain untested. Desktop picker and effective session models were inaccessible. CLI model discovery required separate authentication. No login or key was supplied. |
| Google Antigravity 2.38.0 | Running desktop app. Its global MCP config points to the workspace binary. Existing unrelated pre/post hooks were left alone. No OJAS native hook was configured. | No provable task submission, hook execution, delivery or usage. A running app and registered server are insufficient evidence. |

The original VS Code workspace MCP file, Codex config and Antigravity MCP file target bin/ojas. That binary's help lacked the new hook command. A historical VS Code server log contained a spawn ENOENT. Neither fact establishes the current status of every MCP connection. The disposable trials used a fresh build, leaving that binary and personal settings intact. Standard locations inspected do not exclude managed plugins or other profiles.

macOS denied UI automation with error -25211. The VS Code chat command and Copilot's local usage events permitted a real test without UI scraping. No supported way to submit and verify equivalent tasks in the other desktop sessions was established here. Cursor's launcher installed a missing CLI helper when asked for help. Its new directory and both new symlinks were moved to a private temporary backup, restoring the previous executable paths. No credentials were extracted, no personal hooks were installed, no account or model override was requested, and no billing plan was changed. This is a record of the actions taken, not independent verification of account identity or subscription state.

## Copilot evidence

[Sanitized host events and usage](evidence/copilot-live.json) · [Observed hook timings, local estimates and CLI controls](evidence/hook-observations.json)

Each pair used the same isolated folder, code, fixture, user prompt and host defaults. Every chat had a separate session. No model, temperature, effort or other generation override was supplied. Host events confirmed identical prompt hashes within each pair, the same instruction update, and equal recorded system messages after substituting only the session ID. Hidden provider instructions and all effective generation parameters were not independently observable.

The fixture printed 128 consecutive diagnostic lines and an arithmetic failure. The prompt requested a path, actual minus expected, and an exact annotation if visible. It did not supply the annotation. Each baseline Bash result had 128 copies and no annotation. Each candidate had one copy and the marker `[OJAS: preceding line occurred 128 times total]`. The observed hook returned `modifiedResult` before the next inference. Both candidate answers reproduced the marker. This provides behavioral evidence of delivery without inspecting private transport traffic.

| Trial | Model calls | Host input | Cached reads | Host output | First input after Bash | OJAS process time | Exact task check |
|---|---:|---:|---:|---:|---:|---:|---|
| Write answer file · A | 3 | 49,205 | 39,424 | 519 | 16,599 | Off | Pass |
| Write answer file · B | 4 | 64,133 | 51,200 | 687 | 15,831 | 241.669 ms | Pass |
| Reply only · A | 2 | 32,125 | 28,672 | 162 | 16,514 | Off | Fail |
| Reply only · B | 2 | 31,399 | 28,672 | 257 | 15,787 | 74.675 ms | Pass |

- **Reply-only pair.** The first post-tool input dropped by 727. Summed input dropped by 726 (2.26%). Output increased by 95. Only one pair was measured. The baseline gave the correct location and unevaluated expression 1500 − 1499 instead of the requested numeric 1. Scoring requires both path and literal result. Correctness was 1/2 for A and 2/2 for B across both tasks. This does not establish a general accuracy improvement.
- **File-writing pair.** The first post-tool input fell by 768. The candidate had an extra failed patch attempt and retry. Total input increased by 14,928 (30.34%). The first response file appeared after the candidate hook file was placed, but the baseline Bash call preceded installation and its recorded result was unmodified. File state and tool count make this pair unsuitable for isolating savings.
- **Local estimates.** Both candidate Bash results measured 748 → 39 estimated tokens, saving 709 (94.79%) in that text alone. Full-request local estimates were unavailable. The host figures above sum session.usage_record fields over calls. Cache reads are shown separately without adding or subtracting them. They are host-reported usage, not independently audited provider bills.
- **Timing.** The observer measured wall time around the actual OJAS subprocess including startup, excluding host scheduling, approvals, wrapper startup and inference. The first candidate also recorded a 10.881 ms no-op on another tool. No-op events do not count as savings.

## Codex supplemental control

The installed extension's bundled codex-cli 0.180.0-alpha.5.1 ran identical ephemeral read-only probes with the existing session, no model override and no additional key. The second run included a project hook file but reported untrusted/disabled diagnostics. There was no observer event or returned source-reference proof. Neither run establishes enabled optimization.

| CLI trial | Input | Cached input | Output | Path and numeric answer |
|---|---:|---:|---:|---|
| No project hook | 26,771 | 23,435 | 102 | Pass |
| Hook present, execution unverified | 26,772 | 23,435 | 88 | Pass |

No reduction or overhead is attributed to that hook. No model ID comparison was available for these CLI runs. In the actual extension session a separate manual MCP call distilled 2,990 characters to 45. Those are log character counts only.

## Supported boundaries and reproduction

[GitHub's hooks reference](https://docs.github.com/en/copilot/reference/hooks-reference) documents result replacement. [Codex hooks](https://developers.openai.com/codex/hooks) require trust and add developer context at prompt submission. They can increase input. [Cursor hooks](https://cursor.com/docs/agent/hooks) limit this replacement field to eligible MCP results. [Antigravity native hooks](https://antigravity.google/docs/hooks) document overwriteResult for tool output. None of these mechanisms controls the entire provider request.

Use the [validation helper](../scripts/live-validation.py) in a trusted checkout. It prepares private temporary code copies, each initialized on ojas-optimization. It does not submit prompts, grant trust, switch accounts or install a global hook.

1. Run `D=$(python3 scripts/live-validation.py prepare)` and choose a host ID from copilot, codex, cursor and antigravity. Set `H=copilot` for the tested path.
2. Open `$D/$H` in the intended host. Check the selected model, consent and generation settings. Use a fresh session for each arm. Submit the same text from `$D/$H.prompt` with the same reply-only instruction. Wait for A to finish. Record the model actually used and counts. For Cursor, keep the fixture MCP server enabled in both arms. It retrieves a controlled uncompressed log, since a shell command would miss the MCP-only adapter.
3. Run `python3 scripts/live-validation.py enable "$D" "$H"`. Review the exact command through the host's own trust controls, reload if needed and repeat in a fresh chat. If the model or instructions change, reject the pair. No trust setting is written by the helper.
4. Inspect `$D/events.jsonl` and `$D/metrics/analytics.jsonl` if created. Compare the host's delivered result, answer and per-call usage. For the tested Copilot event format, `python3 scripts/live-validation.py copilot-report "$D"` emits a restricted summary for matching disposable sessions. No prompt text, transcript, account identifier or session ID is exported.
5. Run `python3 scripts/live-validation.py disable "$D" "$H"` after the test. It only removes the unchanged disposable hook. Close the test workspace. Repeat separately for each available model with user-controlled model choice.

The two active test hooks were disabled after capture. The repository test suite, race detector, vet, dashboard JavaScript syntax check and isolated onboarding smoke test passed. Fixture preparation and enable/disable checks are separate from live host validation.
