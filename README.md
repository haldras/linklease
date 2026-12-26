# linklease

<img src="logo.png" width="300" height="300" alt="The linklease gopher sitting on a coil of Ethernet cable and watching a stopwatch">

`linklease` lets you put a time limit on network access.

Suppose you start a virtual machine to run a build. It needs network
access to download dependencies. If the build service crashes, the VM
can keep running with access to your network.

Give the VM's network interface a 30-second lease. As long as the
build is running, the service renews the lease every 10 seconds. Each
renewal resets the clock to 30 seconds.

If the service crashes, the renewals stop. When the lease expires,
Linux blocks traffic in both directions, even on open connections.
The VM keeps running.

## Try it

On Linux 6.6 or later with [TCX] and bpffs mounted at `/sys/fs/bpf`,
build the command from the repository root.

```sh
go build -o linklease ./cmd/linklease
```

Give the loopback interface (`lo`) a three-second lease. `unshare`
creates a temporary network namespace so this only affects the
example's own loopback interface.

```sh
sudo unshare --net sh -e <<'EOF'
ip link set lo up
./linklease attach lo --ttl 3s
ping -c 1 127.0.0.1

sleep 3
ping -c 1 -W 1 127.0.0.1 || echo "No reply"
./linklease status lo

./linklease detach lo
ping -c 1 127.0.0.1
EOF
```

The first ping succeeds. The second gets no reply because the lease
has expired. `status` shows how many packets the kernel dropped.

```text
lo expired  remaining 0s  dropped 1
```

The last ping succeeds because `detach` removes the filters. To block
traffic before the lease expires, use `revoke` instead.

## Share a deadline

Suppose a build needs two VMs. One compiles the code and the other
runs the tests. You want both to lose network access if the build
service stops.

Give both interfaces the same lease. If the second VM joins when the
first has 12 seconds left, **both have 12 seconds left**. Renew the
lease once and the clock resets to 30 seconds for both.

The two VMs connect to the host through virtual network interfaces
called `tap0` and `tap1`. With both interfaces down, create a lease
called `build42` on the first and add the second to it.

```sh
sudo ./linklease attach tap0 --name build42 --ttl 30s
sudo ./linklease join build42 tap1
```

Once both commands succeed, bring the interfaces up. While the build
runs, the service only needs to renew `build42`.

```sh
sudo ./linklease renew build42 --ttl 30s
sudo ./linklease status build42
```

The remaining time applies to both VMs. The drop count includes packets
from both interfaces. Add `--json` to `status` for machine-readable output
with the remaining time in nanoseconds.

When the build ends, `sudo ./linklease revoke build42` blocks traffic on
both interfaces at once. Detaching the lease removes both sets of filters.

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

## Logo credit

The linklease gopher is based on the [Go gopher](https://go.dev/blog/gopher)
by Renee French ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)).

[TCX]: https://pkg.go.dev/github.com/cilium/ebpf/examples/tcx
