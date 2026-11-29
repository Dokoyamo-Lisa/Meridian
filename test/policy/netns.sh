#!/bin/sh
# The port policy on a real network stack (internal/agent/policy_netns_test.go): two servers - each a
# network namespace of its own, one with SSH on 22 and one on 2222 - run side by side, each with clients
# in a namespace of their own. Needs Linux with unprivileged user namespaces, nft, socat, python3 and
# nsenter; nothing outside the namespaces is touched.
set -eu
cd "$(dirname "$0")/../.."
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
go test -c -o "$out/agent.test" ./internal/agent/
pids=""
for port in 22 2222; do
  ( MERIDIAN_NETNS_TEST=1 MERIDIAN_NETNS_SSH=$port unshare -rn "$out/agent.test" -test.run '^TestPolicyNetns$' -test.v -test.count=1 \
      > "$out/server-$port.log" 2>&1; echo $? > "$out/server-$port.code" ) &
  pids="$pids $!"
done
wait $pids
fail=0
for port in 22 2222; do
  echo "== server with SSH on $port"
  grep -E '^(=== RUN|--- |PASS|FAIL|ok)|policy_netns_test' "$out/server-$port.log" || cat "$out/server-$port.log"
  [ "$(cat "$out/server-$port.code")" = 0 ] || fail=1
done
exit $fail
