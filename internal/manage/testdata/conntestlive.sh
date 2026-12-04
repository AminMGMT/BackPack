#!/bin/bash
# The Connection Test across two network namespaces, one playing the Iran
# server and one the kharej, on a 70 ms path. Run under
#   unshare --map-auto --map-root-user --net --mount --fork
# by TestTheConnectionTestAcrossARealPath.
#
# Env: BIN (the engine), TESTBIN (the test binary, re-run as the Iran side),
# W (work dir), SOAK (seconds), FILTER (packets a flow may carry before the
# path drops the rest of it — what an Iran route was measured doing; unset for
# a clean path), FLOWLIMIT (megabytes a second each TCP flow may carry, the
# rest dropped: a per-flow throttle), PATHMTU (the veth MTU, to test the path-MTU measurement),
# NETEM (more netem options for both ends, e.g. "rate 200mbit loss 0.5%";
# "limit 100000" for many sockets at gigabit rates, past the 1000 packets
# netem queues by default and drops beyond),
# POLICE (a rate such as "100mbit": each end's outgoing traffic above it is
# dropped at once, with no queue — the policer some providers run, which a
# window controller cannot see coming the way it sees a queue fill).
set -u
mount -t tmpfs none /run 2>/dev/null; mkdir -p /run/netns
ip netns add iran; ip netns add kharej
ip link add vi type veth peer name vk
ip link set vi netns iran; ip link set vk netns kharej
CT_SERVER=10.99.0.1
if [ "${CT_IPV6:-}" = 1 ]; then
  # No IPv4 address on the inter-server link: a passing tunnel cannot have
  # silently fallen back to IPv4. Inner tunnel addresses remain independent.
  ip -n iran -6 addr add fd99::1/64 dev vi nodad
  ip -n kharej -6 addr add fd99::2/64 dev vk nodad
  CT_SERVER=fd99::1
else
  ip -n iran addr add 10.99.0.1/24 dev vi; ip -n kharej addr add 10.99.0.2/24 dev vk
fi
for n in iran kharej; do ip -n $n link set lo up; done
ip -n iran link set vi up; ip -n kharej link set vk up
if [ -n "${PATHMTU:-}" ]; then
  ip -n iran link set vi mtu "$PATHMTU"; ip -n kharej link set vk mtu "$PATHMTU"
fi
ip netns exec iran tc qdisc add dev vi root netem delay 35ms ${NETEM:-}
ip netns exec kharej tc qdisc add dev vk root netem delay 35ms ${NETEM:-}
if [ -n "${POLICE:-}" ]; then
  # On the way out (clsact egress), not the way in: pck and xdi read with
  # packet sockets, which see an arriving packet before an ingress policer
  # could drop it — a policer on the path drops it before it arrives at all.
  for pair in "iran vi" "kharej vk"; do
    set -- $pair
    ip netns exec "$1" tc qdisc add dev "$2" clsact
    ip netns exec "$1" tc filter add dev "$2" egress matchall action police rate "$POLICE" burst 64k drop
  done
fi
# A strict rp_filter drops a forged source before the spoof carrier sees it,
# and a loose one does too here, where no default route covers it; off, as
# l3live.sh has it. A real server with a default route needs only loose (2).
for n in iran kharej; do
  ip netns exec $n sysctl -qw net.ipv4.conf.all.rp_filter=0 net.ipv4.conf.default.rp_filter=0
done
ip netns exec iran sysctl -qw net.ipv4.conf.vi.rp_filter=0
ip netns exec kharej sysctl -qw net.ipv4.conf.vk.rp_filter=0

if [ -n "${FILTER:-}" ]; then
  # Every flow crossing the path is cut after FILTER packets, both ways.
  for dir in "INPUT -i vi" "OUTPUT -o vi"; do
    ip netns exec iran iptables -A $dir -m connbytes --connbytes "$FILTER": \
      --connbytes-dir both --connbytes-mode packets -j DROP
  done
fi

if [ -n "${FLOWLIMIT:-}" ]; then
  # Every flow crossing the path is policed to FLOWLIMIT megabytes a second,
  # each one on its own (srcip, srcport, dstip, dstport): the per-flow
  # throttle an Iran route applies, where several flows together get more.
  # In bytes, not packets: a veth hands over 64 KiB GSO packets.
  ip netns exec iran iptables -A INPUT -i vi -p tcp -m hashlimit --hashlimit-above "${FLOWLIMIT}mb/s" \
    --hashlimit-burst "$((FLOWLIMIT * 2))mb" --hashlimit-mode srcip,srcport,dstip,dstport --hashlimit-name flowin -j DROP
  ip netns exec iran iptables -A OUTPUT -o vi -p tcp -m hashlimit --hashlimit-above "${FLOWLIMIT}mb/s" \
    --hashlimit-burst "$((FLOWLIMIT * 2))mb" --hashlimit-mode srcip,srcport,dstip,dstport --hashlimit-name flowout -j DROP
fi

mkdir -p "$W"
rm -f "$W/link"
ip netns exec iran env CT_ROLE=iran CT_HOST="$CT_SERVER" CT_W="$W" CT_SOAK="$SOAK" CT_PRESET="${PRESET:-}" CT_ONLY="${ONLY:-}" BIN="$BIN" \
  "$TESTBIN" -test.run '^TestConnTestIranSide$' -test.v -test.timeout 25m > "$W/iran.out" 2>&1 &
IP=$!
for i in $(seq 60); do [ -s "$W/link" ] && break; sleep 1; done
if [ ! -s "$W/link" ]; then echo "RESULT FAIL the Iran side printed no link"; cat "$W/iran.out"; exit 1; fi

HP=""
if [ -n "${HOLD_DIRECT_PORT:-}" ]; then
  ip netns exec kharej python3 "$(dirname "$0")/conntestportholder.py" "$W/link" "$W/heldport" > "$W/holder.out" 2>&1 &
  HP=$!
  for i in $(seq 20); do [ -s "$W/heldport" ] && break; sleep 0.1; done
  if [ ! -s "$W/heldport" ]; then
    kill "$HP" "$IP" 2>/dev/null
    echo "RESULT FAIL could not occupy the original Kharej port"; cat "$W/holder.out"; exit 1
  fi
fi

ip netns exec kharej "$BIN" link apply "$(cat "$W/link")" > "$W/kharej.out" 2>&1
KC=$?
if [ -n "$HP" ]; then kill "$HP" 2>/dev/null; wait "$HP" 2>/dev/null; fi
wait $IP
IC=$?
echo "--- iran"; cat "$W/iran.out"
echo "--- kharej (exit $KC)"; cat "$W/kharej.out"
[ $IC -eq 0 ] && echo "RESULT DONE" || echo "RESULT FAIL iran side exit $IC"
