// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package integration_test

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/haldras/linklease"
	"github.com/stretchr/testify/require"
	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
)

// Keep the test thread in private network namespaces. Its sockets retain
// their namespace when the thread moves between the ends of the veth pair.
type pair struct {
	left, right    netns.NsHandle
	client, server *net.UDPConn
	lease          linklease.Lease
}

func network(t testing.TB) *pair {
	t.Helper()
	runtime.LockOSThread()
	home, err := netns.Get()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, netns.Set(home))
		require.NoError(t, home.Close())
		runtime.UnlockOSThread()
	})
	ns := func() netns.NsHandle {
		n, err := netns.New()
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, n.Close()) })
		return n
	}
	p := &pair{right: ns(), lease: linklease.Lease(fmt.Sprintf("test-%d-%d", os.Getpid(), time.Now().UnixNano()))}
	p.left = ns()
	require.NoError(t, netlink.LinkAdd(&netlink.Veth{
		LinkAttrs: netlink.LinkAttrs{Name: "ll0"}, PeerName: "ll0", PeerNamespace: netlink.NsFd(p.right),
	}))
	setup := func(addr string) {
		dev, err := netlink.LinkByName("ll0")
		require.NoError(t, err)
		ip, err := netlink.ParseAddr(addr)
		require.NoError(t, err)
		require.NoError(t, netlink.AddrAdd(dev, ip))
		require.NoError(t, netlink.LinkSetUp(dev))
	}
	setup("192.0.2.1/30")
	require.NoError(t, netns.Set(p.right))
	setup("192.0.2.2/30")
	p.server, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(192, 0, 2, 2)})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, p.server.Close()) })
	require.NoError(t, netns.Set(p.left))
	p.client, err = net.DialUDP("udp4", nil, p.server.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, p.client.Close()) })
	return p
}

func (p *pair) attach(t testing.TB, ttl time.Duration) {
	t.Helper()
	require.NoError(t, p.lease.Attach("ll0", ttl))
	t.Cleanup(func() { require.NoError(t, p.lease.Detach()) })
}

func (p *pair) deliver(t testing.TB, blocked bool) {
	t.Helper()
	// Write in both directions. Each read must have its own outcome, even
	// when the first packet is dropped.
	_, err := p.client.Write([]byte("request"))
	require.NoError(t, err)
	_, err = p.server.WriteToUDP([]byte("reply"), p.client.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	read := func(c *net.UDPConn, want string) {
		t.Helper()
		timeout := time.Second
		if blocked {
			timeout = 80 * time.Millisecond
		}
		require.NoError(t, c.SetReadDeadline(time.Now().Add(timeout)))
		var buf [16]byte
		n, err := c.Read(buf[:])
		if blocked {
			require.ErrorIs(t, err, os.ErrDeadlineExceeded)
			return
		}
		require.NoError(t, err)
		require.Equal(t, want, string(buf[:n]))
	}
	read(p.server, "request")
	read(p.client, "reply")
}
