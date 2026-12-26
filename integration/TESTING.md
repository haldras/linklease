# Testing linklease

Run `go test -race ./...` at the repository root for the Go API and CLI.
The kernel tests live in a separate module so only those tests need the
netlink and network namespace libraries.

## With Go

Use a disposable Linux 6.6+ machine with TCX, bpffs mounted at
`/sys/fs/bpf` and a C compiler for the race detector. Build as your
regular user. The tests need root to create network namespaces and load
BPF programs. Review the code before running it with privileges.

```sh
go test -C integration -c -race -tags=integration -o /tmp/linklease.test .
sudo /tmp/linklease.test -test.v -test.shuffle=on -test.timeout=2m
```

Each test creates a veth pair between two private network namespaces.
The suite sends UDP packets both ways, renews and revokes leases and
checks delivery after detach. The crash test kills its own child process
after it has installed both filters.

## With Docker

Use a disposable Linux VM. The container shares the Docker host's
kernel and needs permission to mount its own bpffs, create namespaces
and attach the filters. Run from the repository root.

```sh
docker build -f integration/Dockerfile -t linklease-test .
docker run --rm --network=none --cap-add BPF --cap-add NET_ADMIN \
  --cap-add SYS_ADMIN --security-opt apparmor=unconfined linklease-test
```

## Benchmarks

```sh
go test -run='^$' -bench=. -benchmem .
go test -C integration -c -tags=integration -o /tmp/linklease.test .
sudo /tmp/linklease.test -test.run='^$' -test.bench=. -test.benchmem
```

Compare plain and leased UDP delivery on the same host. The renewal
benchmark includes opening the pinned state and acquiring the lock.
