# OJAS-Layer Command Filter Reference

Inspect filters locally at any time with:
- `ojas filters list`
- `ojas filters inspect <name>`
- `ojas filters test <name> --input <file>`

## Priority 1 — Core Development Commands

| Command | Filter Name | Compression Rules | Never Removed | Fallback Conditions |
|---|---|---|---|---|
| `git status` | `git_status` | Groups staged, unstaged, untracked, and conflicts; strips hint lines | Branch state, conflicts, file paths | `--porcelain`, `--verbose`, or larger than raw |
| `git diff`, `git show` | `git_diff`, `git_show` | Strips redundant `index`/`---`/`+++` headers; smart-truncates >160 lines | `diff --git`, hunks (`@@`), `+`/`-` changes, conflicts | Empty diff or larger than raw |
| `git log` | `git_log` | Compacts multi-line commit blocks to `<short-hash> <subject>` | Commit hashes, subjects | `--format=json` or custom formats |
| `git branch` | `git_branch` | Trims whitespace and bounds >60 lines | Branch names, active `*` marker | Passthrough if <=60 lines |
| `go test` | `go_test` | Summarizes passing packages/tests; strips `=== RUN` and `--- PASS:` | Failed test names, assertions, `file:line`, warnings, exit code | `-json` flag or larger than raw |
| `go build`, `go vet` | `go_build`, `go_vet` | Strips download progress and deduplicates diagnostics | Compiler errors, warnings, `file:line` | `-json` or larger than raw |
| `npm`, `pnpm`, `yarn` | `npm`, `pnpm`, `yarn` | Strips progress bars; keeps summary, peer conflicts, vulnerabilities | Errors, `ERESOLVE`, peer deps, security warnings | `--json` or larger than raw |
| `tsc`, `eslint` | `tsc`, `eslint` | Deduplicates repeated diagnostics | Error codes, `file:line`, warnings | `--format json` |
| `jest`, `vitest`, `pytest` | `jest`, `vitest`, `pytest` | Strips passing test chatter | Failed tests, assertions, tracebacks, `file:line` | `--json` |
| `pip` | `pip` | Strips `Requirement already satisfied:` lines | Conflicts, errors, warnings | `--format=json` |
| `rg`, `grep` | `rg`, `grep` | Groups matches by file when >25 lines (max 10 per file) | File paths, line numbers, matched lines | `<=25` lines or `--json` |
| `find`, `ls`, `tree` | `find`, `ls`, `tree` | Groups `find` by directory when >40 lines; smart-truncates | Directory paths, file names | `<=40` lines (`find`) |
| `docker ps/images/logs/compose` | `docker_*` | Smart-truncates tables; ANSI-strips & deduplicates logs | Container IDs, health, errors, warnings | Larger than raw |

## Priority 2 — Extended Development Commands

| Command | Filter Name | Behavior | Fallback Conditions |
|---|---|---|---|
| `kubectl` | `kubectl_*` | Compresses `logs`; smart-truncates `get`/`describe` | `-o json`, `-o yaml`, `-o wide` |
| `cargo` | `cargo_test`, `cargo_*` | Summarizes passing tests; preserves failures and compiler errors | `--message-format=json` |
| `gh` | `gh_*` | Deduplicates and smart-truncates to 100 lines | `--json` |
| `terraform`, `tofu` | `terraform_*` | Strips `Refreshing state...` / `Reading...` chatter | `-json` |
| `helm` | `helm_*` | Deduplicates and smart-truncates to 80 lines | `--output json` |
| `playwright` | `playwright` | Strips passing `✓` lines; keeps failures | `--reporter=json` |
| `mvn`, `gradle`, `gradlew`, `dotnet` | `mvn`, `gradle`, `dotnet` | Strips download/task progress; keeps compiler errors | Larger than raw |

## Unsupported / Bypassed Commands

Commands with interactive flags (`-i`, `--interactive`, `git add -p`, `docker exec -it`), shell wrappers (`sh -c`), or machine-readable flags (`--json`, `--porcelain`, `-o json`) automatically bypass optimization and return raw output unchanged.
