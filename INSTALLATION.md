# Installation, Upgrade & Uninstallation Guide

## Build from Source (macOS, Linux, Windows)
Requires Go 1.24+:
```bash
git clone -b ojas-optimization https://github.com/Raghava44u/OJAS-Token-Optimization.git
cd OJAS-Token-Optimization
go build -o ojas ./cmd/ojas
```

## Cross-Platform Release Binaries
```bash
./scripts/build-release.sh 1.0.0
# Outputs binaries + checksums.txt in dist/v1.0.0/
```

## Upgrade
Replace the `ojas` binary with the new release binary and restart `ojas serve`. Existing `~/.ojas/` indexes and analytics remain compatible.

## Uninstall
Remove the `ojas` binary and delete local state:
```bash
rm -rf ~/.ojas
```
