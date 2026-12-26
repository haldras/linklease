# linklease

<img src="logo.png" width="300" height="300" alt="The linklease gopher sitting on a coil of Ethernet cable and watching a stopwatch">

`linklease` attaches a renewable lease to one or more Linux network
interfaces. When the lease expires or you revoke it, eBPF filters
drop incoming and outgoing packets on those interfaces.

Suppose you start a virtual machine to run a build. It needs network
access to download dependencies. If the build service crashes, the VM
can keep running with access to your network.

Give the VM's network interface a 30-second lease. As long as the
build is running, the service renews the lease every 10 seconds. Each
renewal resets the clock to 30 seconds.

If the service crashes, the renewals stop. Even a download already in
progress stops when the lease expires. The VM keeps running.

## Try it

You can try `linklease` in a Docker container without changing your
host's network configuration. In this example, you'll give the
container's loopback interface (`lo`) a three-second lease and use
`ping` to see what happens when it expires.

Run this from the repository root. Docker needs Linux 6.6+ with
[TCX] support. Use a test VM because this container runs without
Docker's default AppArmor profile.

```sh
docker build -t linklease .
docker run --rm -i --network none \
  --cap-drop ALL --cap-add BPF --cap-add NET_ADMIN --cap-add NET_RAW \
  --security-opt apparmor=unconfined --security-opt no-new-privileges \
  --mount type=volume,dst=/sys/fs/bpf,volume-opt=type=bpf,volume-opt=device=bpf \
  linklease <<'EOF'
linklease attach lo --ttl 3s
ping -c 5 -W 1 127.0.0.1
linklease status lo

linklease detach lo
ping -c 1 127.0.0.1
EOF
```

In this run, three of the five requests got a reply. The lease
expired before the fourth request, so the kernel dropped the last
two. You can see both drops in `linklease status`.

```text
5 packets transmitted, 3 packets received, 40% packet loss
lo expired  remaining 0s  dropped 2
```

The final ping gets a reply because `detach` removes the filters.
To block traffic before the deadline, use `revoke`. It ends the
lease immediately and leaves the filters in place.

With `--network none`, the container has only `lo`. Docker gives it
a temporary BPF filesystem and permission to load eBPF programs,
manage its interface and send pings.

## Share a deadline

Suppose a build needs two VMs. One compiles the code and the other
runs the tests. You want both to lose network access if the build
service stops.

Give both interfaces the same lease. If the second VM joins when the
first has 12 seconds left, both have 12 seconds left. Renew the
lease once and the clock resets to 30 seconds for both.

Run the following commands on the Linux host that runs the VMs. It
needs [TCX] to attach the filters and the BPF filesystem mounted at
`/sys/fs/bpf`. Build the command from the repository root with Go.

```sh
go build -o linklease ./cmd/linklease
```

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

You can create a lease in Go and check it later from the command line.
First, add the library to your Go module.

```sh
go get github.com/haldras/linklease@main
```

This program assumes `tap0` already exists and `build42` is a new
lease. Run it on the host with the same privileges as the command.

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

After the program exits, run `sudo ./linklease status build42` to see
how much time is left.

In a build service, call `lease.Renew(30 * time.Second)` every 10
seconds. Call `lease.Revoke()` to stop traffic early. Always check the
returned error. Once a lease expires or is revoked, you cannot renew it.

## How it works

Suppose the build service renews a 30-second lease and crashes five
seconds later. The VM is halfway through a download. It can keep
receiving data for the remaining 25 seconds. Then Linux starts dropping
packets, even though the connection is already open.

When you run `attach`, `linklease` installs two small programs that
Linux runs inside the kernel using eBPF. One checks packets arriving
on the interface and the other checks packets leaving it.

Take the next packet in that download. The program looks up the
deadline in a small table called a BPF map. If there's still time
left, the packet continues through the usual network rules. Otherwise
the program drops it and adds one to the count you see in `status`.
It never reads the contents of the packet.

Every interface on the lease reads the same deadline. A renewal
updates that one entry. Linux measures time since boot, including time
the host spends asleep, so changing the date has no effect on a lease.

### Why the command can exit

Linux keeps references to the filters and their data under
`/sys/fs/bpf/linklease`. This is called pinning. Once `attach` succeeds,
the kernel keeps checking packets even if the process that installed
the filters exits. Rebooting the host removes the pins.

Keep the pins and the host's network settings out of the VM's control.
A process with permission to remove the filters can restore access.

### Which traffic is covered?

A lease on `tap0` applies to every packet that reaches its incoming
or outgoing filter. That includes SSH over TCP, DNS queries over
UDP and pings over ICMP. The filters cover both IPv4 and IPv6,
as well as non-IP traffic such as ARP requests and replies.

Suppose you're logged in to the VM over SSH through `tap0`. When
the lease expires or you revoke it, the filters drop packets
carrying your commands to the VM and packets carrying the output
back to you. Packets that already passed the check can still arrive.

The same lease has no effect on traffic that stays inside the VM
on its loopback interface. If the VM can also reach the network
through `tap1`, add `tap1` to the lease to cover that traffic too.

### Attaching and replacing interfaces

Run `attach` or `join` while the interface is down. Bring it up only
after the command succeeds. If you replace the interface, attach the
new one even if it has the same name.

`status` reads the lease and its counters. It cannot tell you
whether the original interface still exists.

### Lease names

By default, the lease takes the interface's name. Give each build a
fresh name with `--name` so a late command from a previous build cannot
affect the next one. Use 1 to 64 ASCII letters, digits, dots, underscores
or hyphens. The names `.` and `..` are reserved.

### Interfaces in different network namespaces

A network namespace gives a process its own set of interfaces. Two
namespaces on the same host can each have an interface called `tap0`.

Suppose `build42` is active on the host and you want to add the `tap0`
in a namespace called `worker2`. Use `nsenter --net` to see the interfaces
in `worker2` while keeping the host's BPF filesystem, where the lease
lives.

```sh
sudo nsenter --net=/run/netns/worker2 ./linklease join build42 tap0
```

## Logo credit

The linklease gopher is based on the [Go gopher](https://go.dev/blog/gopher)
by Renee French ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)).

[TCX]: https://pkg.go.dev/github.com/cilium/ebpf/examples/tcx
