# OJAS-Layer Phase 4 Command Optimization Benchmarks

All measurements below were produced locally on macOS (`darwin/arm64`, Apple M5) using synthetic, reproducible fixtures in `internal/cmdopt/benchmark_test.go` and `internal/gateway/benchmark_test.go`.

> **Note:** Token counts are local estimates produced by `analytics.EstimatePair` (`tiktoken-go` / heuristic), not billed provider API tokens. Direct RTK binary execution was not performed on this company-managed machine; RTK behavior is referenced from source inspection (`rtk` v0.49.0) and marked unavailable for live execution.

## 1. Synthetic Command Engine Benchmarks (`TestSyntheticCommandBenchmarks`)

| Workload | Baseline (Bytes / Est. Tokens) | OJAS Command Engine (Bytes / Est. Tokens) | Byte Reduction | Est. Token Reduction | Filter Used | Exit Code & Errors Preserved |
|---|---:|---:|---:|---:|---|---|
| `go test ./...` (120 pass, 1 fail) | 10,614 B / 3,162 tok | 168 B / 47 tok | 98.42% | 98.51% | `go_test` | Yes (`exit=1`, `checkout_test.go:73`) |
| `git status` (20 modified, 15 untracked) | 1,156 B / 316 tok | 1,058 B / 283 tok | 8.48% | 10.44% | `git_status` | Yes (`exit=0`, all paths) |
| `docker logs app` (250 repeated debug + 1 error) | 11,056 B / 3,353 tok | 129 B / 38 tok | 98.83% | 98.87% | `docker_logs` | Yes (`exit=1`, `pay.go:73`) |
| `npm install` (80 progress lines + summary) | 2,611 B / 914 tok | 60 B / 13 tok | 97.70% | 98.58% | `npm` | Yes (`exit=0`, vulnerabilities kept) |

## 2. Microbenchmark (`BenchmarkGoTestFilter`)

- **Throughput:** `473,023 ns/op` (~0.47 ms per 200-test `go test` output)
- **Memory:** `181,173 B/op`, `34 allocs/op`

## 3. Configuration Comparison Matrix

| Configuration | Engine 1 (Repo AST/Closure) | Engine 2 (Command Filters) | Status on This Machine |
|---|---|---|---|
| **A. Baseline** | No | No | Measured (100% raw) |
| **B. RTK (`0.49.0`)** | No | Yes (Rust + TOML + BUSL-1.1 engine) | Direct execution unavailable (policy) |
| **C. Existing OJAS (`v1.1.2`)** | Yes | Basic `distiller.Distill` / `CompactRepeats` only | Measured in `internal/gateway/benchmark_test.go` |
| **D. OJAS Command Engine** | No | Yes (Go filters + TOML + recovery) | Measured above (10.44%–98.87% on synthetic fixtures) |
| **E. Combined OJAS (Phase 4)** | Yes | Yes (Unified Router, no double compression) | Verified in `internal/router/router_test.go` |

## 4. Reproducing Locally

```bash
go test -v ./internal/cmdopt -run TestSyntheticCommandBenchmarks
go test -bench=. -benchmem ./internal/cmdopt
```
