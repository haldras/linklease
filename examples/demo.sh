#!/bin/sh
# Copyright Haldra 2026
# SPDX-License-Identifier: Apache-2.0

# Only touch the loopback device in a fresh network namespace.
set -eu
exec unshare --net sh -eu <<'DEMO'
command -v ping >/dev/null
lease="demo-$$"
ip link set lo up
./linklease attach lo --name "$lease" --ttl 3s
trap './linklease detach "$lease"' EXIT

probe() {
    if ping -c 1 -W 1 127.0.0.1 >/dev/null 2>&1; then
        echo "ping succeeded"
    else
        echo "no reply"
        return 1
    fi
}

printf 'Lease active:  '
probe
sleep 3
printf 'Lease expired: '
if probe; then exit 1; fi
status=$(./linklease status "$lease")
echo "$status"
echo "$status" | grep -Eq ' expired .* dropped [1-9][0-9]*$'

./linklease detach "$lease"
trap - EXIT
printf 'Detached:      '
probe
DEMO
