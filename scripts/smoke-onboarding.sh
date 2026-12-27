#!/usr/bin/env bash
set -euo pipefail
ojas="$1"
export OJAS_DATA_DIR="$(mktemp -d)"
cleanup() {
  "$ojas" stop || true
  rm -rf "$OJAS_DATA_DIR"
}
trap cleanup EXIT
"$ojas" doctor
"$ojas" setup </dev/null
"$ojas" start
curl -fsS --noproxy '*' http://127.0.0.1:4242/api/health
"$ojas" restart
curl -fsS --noproxy '*' http://127.0.0.1:4242/api/integrations
"$ojas" stop
if curl -fsS --noproxy '*' http://127.0.0.1:4242/api/health >/dev/null 2>&1; then
  echo 'Managed service still running after stop' >&2
  exit 1
fi
"$ojas" uninstall
"$ojas" analytics
