# Reproducing the architecture and gateway checks

Run from the repository root. The frozen tree has no Git metadata, so working
tree changes cannot boost files in either selection. Keep the Token-Red name
because it appears in the manifest.

```sh
d=$(mktemp -d)
mkdir "$d/Token-Red"
git archive 7915cad | tar -x -C "$d/Token-Red"
export OJAS_DATA_DIR="$d/data"
query='Explain the complete architecture of the OJAS-Layer repository, including its main modules, dependencies and request-processing flow.'
(cd "$d/Token-Red" && go run ./cmd/ojas optimize --repo "$d/Token-Red" --query "$query") > "$d/old.json"
OJAS_BENCH_REPO="$d/Token-Red" OJAS_BENCH_BEFORE="$d/old.json" go test -count=1 -v ./internal/engine -run TestArchitectureContext
go test -count=1 -v ./internal/gateway -run TestGatewayPairs
```

The original heuristic measured 44,609 → 3,400. Recounting the same baseline
and previous context with o200k_base gives 43,899 → 3,276. The revised
selector initially gave 43,899 → 15,994. Removing the repeated task from the bundle gives 43,899 → 15,966 (63.63% reduction). The benchmark pins a tokenizer hint for comparability. It does not select a model for the editor. Coverage increased from 4 to 17 of 17
production directories. A directory counts if a production file was successfully
folded, even if only signatures remain. Missing dependencies are direct
indexed local import targets absent from the included directories. Resolution
covers module-local Go imports and relative paths. Dynamic calls and external
packages are outside this measure. The engine test separately verifies five
core files and the sequence of engine calls for two equivalent questions.

The gateway test sends identical synthetic prompts with bypass enabled and
disabled. It checks both answers against the expected location. The default
loopback upstream extracts a location from the received text. It measures
information retention, not language model reasoning. The log fixtures measured
990 → 30 and 985 → 25 with the original log filter. The conservative duplicate-only path retains a count and measures 990 → 48 and 985 → 43. The folded-context control measured 533 → 533.

For a live run, supply OJAS_BENCH_OPENAI_KEY only to the gateway test command
through a secret manager. This opts into six potentially billable requests to
OpenAI using gpt-4o-mini. Only synthetic prompts are sent. The signed provider
input delta uses both responses' usage.prompt_tokens. If either is unavailable
the benchmark reports no provider savings figure. Local counts exclude chat
framing, output, and the surrounding tool response. No billing claim follows
from these estimates.

## MCP transport check

On the working repository, the same architecture query returned 74,016 bytes of MCP result text in default mode versus 139,302 with include_details enabled. Both had identical optimized_context values. These byte counts depend on the working tree and measure duplicate JSON removal, not billed tokens. Run `go test -count=1 ./internal/mcp -run TestCompactModelIndependentContext` to check equivalence on a stable fixture.
