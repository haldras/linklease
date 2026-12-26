# linklease

[![OpenSSF Scorecard][scorecard-badge]][scorecard]

`linklease` is a Go library and command-line tool that lets you put a
time limit on network access.

Suppose you start a virtual machine to run a build. It needs network
access to download dependencies. If the build service crashes, the VM
can keep running with access to your network.

Give the VM's network interface a 30-second lease. As long as the
build is running, the service renews the lease every 10 seconds. Each
renewal resets the clock to 30 seconds.

If the service crashes, the renewals stop. When the lease expires,
Linux blocks traffic in both directions, even on open connections.
The VM keeps running.

## Watch a lease expire

The [demo] pings `127.0.0.1` three times. It runs in a temporary network
namespace with its own loopback interface, so your network connection
stays up.

On Linux 6.6 or later with [TCX], Go, `ip`, `ping`, `unshare` and bpffs
mounted at `/sys/fs/bpf`, run

```sh
git clone https://github.com/haldras/linklease.git
cd linklease
go build -o linklease ./cmd/linklease
sudo ./examples/demo.sh
```

```text
Lease active:  ping succeeded
Lease expired: no reply
demo-816657 expired  remaining 0s  dropped 1
Detached:      ping succeeded
```

The first ping gets a reply. Three seconds later, the same interface
is still up, but the lease has expired. The kernel drops the second
ping. The script removes the filters and the third ping gets a reply.
The lease name and drop count can vary.

## Manage a lease

Suppose `tap0` connects a VM to the network. With the interface down,
give it 30 seconds of network access, then bring it up.

```sh
sudo ./linklease attach tap0 --ttl 30s
sudo ip link set tap0 up
sudo ./linklease status tap0
```

Run `sudo ./linklease renew tap0 --ttl 30s` before the deadline to
keep access. To cut it off early, run `sudo ./linklease revoke tap0`.

**Revoke blocks traffic. Detach removes the filters.** Take the interface
down before detaching if it must stay isolated.

```sh
sudo ip link set tap0 down
sudo ./linklease detach tap0
```

## Share a deadline

Give the lease a name when the interface name alone is ambiguous. With
two existing network namespaces that share a bpffs mount, run

```sh
sudo ip netns exec worker1 ./linklease attach tap0 --name build42 --ttl 30s
sudo ip netns exec worker2 ./linklease join build42 tap0
sudo ./linklease renew build42 --ttl 30s
sudo ./linklease status build42 --json
sudo ./linklease revoke build42
```

One renewal updates both interfaces. Joining leaves the deadline alone.
Status reports the lease name, state, remaining nanoseconds and total
drops across all members. Detaching a lease removes all its filters.

## Use it from Go

```sh
go get github.com/haldras/linklease@main
```

```go
package main

import (
    "log"
    "time"

    "github.com/haldras/linklease"
)

func main() {
    lease := linklease.Lease("build42")
    if err := lease.Attach("tap0", 30*time.Second); err != nil {
        log.Fatal(err)
    }
    // The lease stays in force after this process exits.
}
```

Call `lease.Renew(30 * time.Second)` on each heartbeat. A renewal sets
the remaining time from now. It cannot revive a lease that has already
expired or been revoked. Call `lease.Revoke()` to stop traffic early.

## How it works

Two eBPF programs run on the interface, one for incoming packets and
one for outgoing packets. They read a shared deadline from a BPF map and
compare it with time since boot, including suspend. While the lease is
active they pass the packet on to the next filter. Otherwise they count
and drop it. The programs do not inspect packet contents.

The links and maps are pinned under `/sys/fs/bpf/linklease`. A lease name
is unique within that mount. Use a fresh name for each workload so a late
command cannot act on a different worker. Names take 1 to 64 ASCII
letters, digits, dots, underscores or hyphens, except `.` and `..`.

Attach or join while the device is down. Bring it up only after success.
The hooks cover traffic through that device. They cannot recall packets
already past the hook or cover another path. A replacement device needs
a new attachment, even if it has the same name. Status reads the maps,
so it cannot tell you whether the device still exists.

Keep the pins and network administration privileges outside the workload.
A privileged process can remove the filters. Pins do not survive a reboot.

[scorecard-badge]: https://api.scorecard.dev/projects/github.com/haldras/linklease/badge
[scorecard]: https://scorecard.dev/viewer/?uri=github.com/haldras/linklease
[demo]: examples/demo.sh
[TCX]: https://pkg.go.dev/github.com/cilium/ebpf/examples/tcx
