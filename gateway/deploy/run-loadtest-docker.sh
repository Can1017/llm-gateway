#!/usr/bin/env bash
# Run SSE load test inside ark-infra (WSL / Linux). Bypasses host :8080 port forwarding.
#
#   export GATEWAY_API_KEY=sk-xxx
#   ./gateway/deploy/run-loadtest-docker.sh --concurrency 500
#   ./gateway/deploy/run-loadtest-docker.sh --target gateway-1

set -euo pipefail

CONCURRENCY=500
TARGET=nginx
TIMEOUT=180
MODEL=""

usage() {
  echo "Usage: $0 [--concurrency N] [--target nginx|gateway-1|gateway-2|gateway-3] [--timeout SEC] [--model NAME]"
  exit 1
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --concurrency) CONCURRENCY="$2"; shift 2 ;;
    --target) TARGET="$2"; shift 2 ;;
    --timeout) TIMEOUT="$2"; shift 2 ;;
    --model) MODEL="$2"; shift 2 ;;
    -h|--help) usage ;;
    *) echo "unknown arg: $1"; usage ;;
  esac
done

if [[ -z "${GATEWAY_API_KEY:-}" ]]; then
  echo "error: set GATEWAY_API_KEY" >&2
  exit 2
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
RESULTS_DIR="$REPO_ROOT/gateway/loadtest-results"
mkdir -p "$RESULTS_DIR"

case "$TARGET" in
  nginx) GATEWAY_URL="http://nginx" ;;
  gateway-1|gateway-2|gateway-3) GATEWAY_URL="http://${TARGET}:9081" ;;
  *) echo "invalid target: $TARGET"; exit 2 ;;
esac

STAMP="$(date +%Y%m%d-%H%M%S)"
JSON_OUT="/results/report-${STAMP}.json"
FAILURES_OUT="/results/failures-${STAMP}.json"

echo "=== In-network SSE load test ==="
echo "Target: $GATEWAY_URL | Concurrency: $CONCURRENCY | Results: $RESULTS_DIR"
echo

cd "$REPO_ROOT"

ARGS=(
  compose --profile loadtest run --rm
  -v "${RESULTS_DIR}:/results"
  sse-loadtest
  -gateway "$GATEWAY_URL"
  -api-key "$GATEWAY_API_KEY"
  -concurrency "$CONCURRENCY"
  -timeout "$TIMEOUT"
  -body-file /etc/arkgateway/example_request.json
  -json-out "$JSON_OUT"
  -failures-out "$FAILURES_OUT"
)
if [[ -n "$MODEL" ]]; then
  ARGS+=(-model "$MODEL")
fi

docker "${ARGS[@]}"
