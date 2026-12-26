// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package linklease

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cilium/ebpf"
	"golang.org/x/sys/unix"
)

const root = "/sys/fs/bpf/linklease"

// Serialise changes across processes, including detach and name reuse.
// Closing the directory releases the lock even after a crash.
func (l Lease) withLock(fn func(string) error) error {
	if err := l.validate(); err != nil {
		return err
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(filepath.Dir(root), &fs); err != nil {
		return err
	}
	if fs.Type != unix.BPF_FS_MAGIC {
		return fmt.Errorf("mount bpffs at %s", filepath.Dir(root))
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	f, err := os.Open(root)
	if err != nil {
		return err
	}
	defer release(f)
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return fmt.Errorf("lock %s: %w", root, err)
	}
	// bpffs reserves dots. Escape them with a character outside the name alphabet.
	dir := filepath.Join(root, strings.ReplaceAll(string(l), ".", "@"))
	if err := fn(dir); err != nil {
		return fmt.Errorf("lease %q: %w", l, err)
	}
	return nil
}

// eBPF reads host boot time. Refuse an offset clock instead of writing
// a deadline that could keep the interface open longer than requested.
func bootTime() (uint64, error) {
	data, err := os.ReadFile("/proc/self/timens_offsets")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == "boottime" && (len(fields) != 3 || fields[1] != "0" || fields[2] != "0") {
			return 0, errors.New("linklease requires the host boot clock")
		}
	}
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts); err != nil {
		return 0, err
	}
	return uint64(ts.Nano()), nil
}

func device(name string) (int, uint64, error) {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return 0, 0, err
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = unix.Close(fd) }()
	cookie, err := unix.GetsockoptUint64(fd, unix.SOL_SOCKET, unix.SO_NETNS_COOKIE)
	return iface.Index, cookie, err
}

func createWord(dir, name string) (*ebpf.Map, error) {
	m, err := ebpf.NewMap(&ebpf.MapSpec{Name: "ll_" + name, Type: ebpf.Array, KeySize: 4, ValueSize: 8, MaxEntries: 1})
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", name, err)
	}
	if err := m.Pin(filepath.Join(dir, name)); err != nil {
		release(m)
		return nil, err
	}
	return m, nil
}

func attach(dir, iface string, ttl time.Duration) (err error) {
	index, cookie, err := device(iface)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	deadline, err := createWord(dir, "deadline")
	if err != nil {
		return err
	}
	defer release(deadline)
	drops, err := createWord(dir, "drops")
	if err != nil {
		return err
	}
	defer release(drops)
	// A zero deadline keeps the gate closed until both links are pinned.
	if err = bind(dir, index, cookie, deadline, drops); err != nil {
		return err
	}
	now, err := bootTime()
	if err != nil {
		return err
	}
	return deadline.Put(uint32(0), now+uint64(ttl))
}

func join(dir, iface string) error {
	index, cookie, err := device(iface)
	if err != nil {
		return err
	}
	deadline, err := ebpf.LoadPinnedMap(filepath.Join(dir, "deadline"), nil)
	if err != nil {
		return err
	}
	defer release(deadline)
	now, end, err := readDeadline(deadline)
	if err != nil {
		return err
	}
	if err := active(now, end); err != nil {
		return err
	}
	drops, err := ebpf.LoadPinnedMap(filepath.Join(dir, "drops"), nil)
	if err != nil {
		return err
	}
	defer release(drops)
	return bind(dir, index, cookie, deadline, drops)
}

func readDeadline(deadline *ebpf.Map) (uint64, uint64, error) {
	var end uint64
	if err := deadline.Lookup(uint32(0), &end); err != nil {
		return 0, 0, err
	}
	now, err := bootTime()
	return now, end, err
}

func update(dir string, ttl time.Duration) error {
	deadline, err := ebpf.LoadPinnedMap(filepath.Join(dir, "deadline"), nil)
	if err != nil {
		return err
	}
	defer release(deadline)
	if ttl == 0 {
		return deadline.Put(uint32(0), uint64(0))
	}
	now, end, err := readDeadline(deadline)
	if err != nil {
		return err
	}
	if err := active(now, end); err != nil {
		return err
	}
	return deadline.Put(uint32(0), now+uint64(ttl))
}

func status(dir string) (Status, error) {
	deadline, err := ebpf.LoadPinnedMap(filepath.Join(dir, "deadline"), nil)
	if err != nil {
		return Status{}, err
	}
	defer release(deadline)
	drops, err := ebpf.LoadPinnedMap(filepath.Join(dir, "drops"), nil)
	if err != nil {
		return Status{}, err
	}
	defer release(drops)
	var count uint64
	if err := drops.Lookup(uint32(0), &count); err != nil {
		return Status{}, err
	}
	now, end, err := readDeadline(deadline)
	if err != nil {
		return Status{}, err
	}
	return snapshot(now, end, count), nil
}

func detach(dir string) error {
	pins, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	// The kernel can defer releasing the last reference. Explicit detach
	// makes the first packet after this call independent of that timing.
	for _, pin := range pins {
		if strings.HasPrefix(pin.Name(), "net") {
			if err := unhook(filepath.Join(dir, pin.Name())); err != nil {
				return err
			}
		}
	}
	return os.RemoveAll(dir)
}

// Closing these descriptors only releases a reference. Pinned objects survive.
func release(c io.Closer) { _ = c.Close() }
