#!/usr/bin/env bash
# All network changes occur in disposable namespaces, including /run/netns.
set -euo pipefail
for tool in unshare ip wg ping mount; do
  command -v "$tool" >/dev/null || { echo "Missing test dependency: $tool" >&2; exit 1; }
done
binary=$(realpath "${1:-./kiwimesh}")
exec unshare --user --map-root-user --net --mount bash -s -- "$binary" <<'TEST'
set -euo pipefail
binary=$1
mount --make-rprivate /
mount -t tmpfs tmpfs /run
work=$(mktemp -d)
server_pid=
trap 'if [[ -n $server_pid ]]; then kill "$server_pid" 2>/dev/null || true; wait "$server_pid" 2>/dev/null || true; fi; ip netns del a 2>/dev/null || true; ip netns del b 2>/dev/null || true; rm -rf "$work"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
km() { local ns=$1; shift; ip netns exec "$ns" "$binary" "$@"; }

ip netns add a
ip netns add b
ip link add va type veth peer name vb
ip link set va netns a
ip link set vb netns b
ip -n a address add 192.0.2.1/24 dev va
ip -n b address add 192.0.2.2/24 dev vb
ip -n a link set va up
ip -n b link set vb up
ip -n a link set lo up
ip -n b link set lo up

pub_a=$("$binary" keygen "$work/a.key")
pub_b=$("$binary" keygen "$work/b.key")
pub_wrong=$("$binary" keygen "$work/wrong.key")
private_a=$(<"$work/a.key")
if "$binary" keygen "$work/a.key" >/dev/null 2>&1; then fail 'overwrote private key'; fi
[[ $(<"$work/a.key") == "$private_a" ]] || fail 'changed existing key'
[[ $(stat -c %a "$work/a.key") == 600 ]] || fail 'key permissions'

configure() {
  cat >"$work/a.json" <<JSON
{"interface":"km-test","address":"$addr_a","private_key_file":"a.key","peers":[{"public_key":"$pub_b","address":"$addr_b","endpoint":"192.0.2.2:51820"}]}
JSON
  cat >"$work/b.json" <<JSON
{"interface":"km-test","address":"$addr_b","private_key_file":"b.key","peers":[{"public_key":"$1","address":"$addr_a"}]}
JSON
}

for family in 4 6; do
  if [[ $family == 4 ]]; then addr_a=10.77.0.1; addr_b=10.77.0.2; bits=32
  else addr_a=fd77::1; addr_b=fd77::2; bits=128; fi
  configure "$pub_a"

  # A conflicting route must survive failure; the partially created tunnel must not.
  ip -n a route add blackhole "$addr_b/$bits"
  if km a up "$work/a.json"; then fail 'accepted a route conflict'; fi
  if ip -n a link show km-test >/dev/null 2>&1; then fail 'rollback left interface'; fi
  [[ $(ip -n a -"$family" route show exact "$addr_b/$bits") == blackhole* ]] || fail 'rollback changed existing route'
  ip -n a route del blackhole "$addr_b/$bits"

  configure "$pub_wrong"
  km a up "$work/a.json"
  km b up "$work/b.json"
  if ip netns exec a ping -n -c 1 -W 1 "$addr_b"; then fail 'unauthorized peer connected'; fi
  km a down km-test
  km b down km-test

  configure "$pub_a"
  km a up "$work/a.json"
  km b up "$work/b.json"
  ip netns exec a ping -n -c 5 -i 0.2 -W 3 "$addr_b"
  ip netns exec b ping -n -c 1 -W 3 "$addr_a"
  # Exercise the full configured MTU without relying on fragmentation.
  if [[ $family == 4 ]]; then payload=1252; else payload=1232; fi
  ip netns exec a ping -n -c 1 -W 3 -M do -s "$payload" "$addr_b"
  status=$(WG_HIDE_KEYS=never km a status km-test)
  [[ $status != *"$private_a"* ]] || fail 'status exposed private key'
  [[ $status == *'latest handshake:'* ]] || fail 'missing authenticated handshake'

  if command -v iperf3 >/dev/null; then
    ip netns exec b iperf3 -s --forceflush >"$work/iperf.log" 2>&1 &
    server_pid=$!
    for attempt in {1..50}; do
      if grep -q 'Server listening' "$work/iperf.log"; then break; fi
      kill -0 "$server_pid" || { cat "$work/iperf.log"; fail 'iperf3 server exited'; }
      sleep 0.1
    done
    grep -q 'Server listening' "$work/iperf.log" || fail 'iperf3 server did not start'
    if [[ $family == 4 ]]; then
      echo 'Baseline: direct veth TCP, one stream, 3 seconds after 1-second warmup'
      ip netns exec a iperf3 -c 192.0.2.2 -t 3 -O 1
    fi
    echo "Tunnel: IPv$family TCP, one stream, 3 seconds after 1-second warmup"
    ip netns exec a iperf3 -c "$addr_b" -t 3 -O 1
    kill "$server_pid"
    wait "$server_pid" || true
    server_pid=
  else
    echo 'Throughput skipped: install iperf3 to measure it; ping reports latency.'
  fi

  if km a up "$work/a.json"; then fail 'replaced an existing interface'; fi
  ip netns exec a ping -n -c 1 -W 3 "$addr_b"
  km a down km-test
  km b down km-test
  if ip -n a link show km-test >/dev/null 2>&1; then fail 'down left interface'; fi
  [[ -z $(ip -n a -"$family" route show exact "$addr_b/$bits") ]] || fail 'down left route'
  echo "PASS: IPv$family connectivity, authentication, rollback, teardown, and MTU"
done

ip -n a link add km-unowned type wireguard
if km a down km-unowned; then fail 'deleted unowned WireGuard interface'; fi
ip -n a link show km-unowned >/dev/null
ip -n a link add km-dummy type dummy
ip -n a link set km-dummy alias kiwimesh
if km a down km-dummy; then fail 'deleted a non-WireGuard interface'; fi
echo 'PASS: interface ownership checks'
TEST
