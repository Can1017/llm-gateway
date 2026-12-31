#!/usr/bin/env bash
# Exercise production Lua with a private server, never a developer's Redis.
set -euo pipefail
cd "$(dirname "$0")/.."
dir=$(mktemp -d /tmp/gateway-redis.XXXXXX)
redis-server --dir "$dir" --port 0 --unixsocket "$dir/db" --save "" --appendonly no >"$dir/server.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" || true; rm -rf "$dir"' EXIT
for i in {1..100}; do [[ -S "$dir/db" ]] && break; sleep 0.03; done
redis_local() { redis-cli --raw -s "$dir/db" "$@"; }
errors=0
expect() {
  if [[ "$1" != "$2" ]]; then
    printf '%s: expected %s, got %s\n' "$3" "$1" "$2" >&2
    errors=$((errors+1))
  fi
}
deduct() {
  redis_local --eval billing/src/main/resources/redis/batch_deduct.lua billing:batch:deduct , tenant 7 "$1" evt
}
redis_local SET balance:tenant:7 9007199254740994 >/dev/null
expect $'1\n1' "$(deduct 9007199254740993)" "large debit"
expect "tenant:7:9007199254740993" "$(redis_local GET balance:evt:evt)" "exact proof"
expect $'0\n1' "$(deduct 9007199254740993)" "duplicate"
expect $'-1\n1' "$(deduct 9007199254740992)" "different debit"
expect "1" "$(redis_local GET balance:tenant:7)" "stored balance"

lua=gateway/internal/ratelimit/lua
# Two gateways sample time just before dispatch. The later timestamp arrives first.
reserve() {
  redis_local --eval "$lua/check_and_deduct.lua" rpm tpm , 10 100 70 "$1" 60000 "$2" 120
}
expect $'1\n1' "$(reserve 100001 a)" "first admission"
expect $'0\n1' "$(reserve 100000 b)" "out-of-order admission"
# Busy keys should not keep expired dedup fields indefinitely.
reconcile() {
  redis_local --eval "$lua/reconcile_tpm.lua" tpm done done:expiry , "$1" 50 "$2" 60000 120 300000
}
expect $'1\n50' "$(reconcile a 100010)" "current usage"
expect $'3\n50' "$(reconcile a 100011)" "duplicate usage"
expect $'2\n50' "$(reconcile c 400011)" "late usage"
expect "0" "$(redis_local HEXISTS done a)" "expired field"
expect "400011:50" "$(redis_local HGET done c)" "current field"
exit "$errors"
