// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package integration_test

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/haldras/linklease"
	"github.com/stretchr/testify/require"
)

// The child attaches the lease and dies without running a single defer.
// Its parent holds the sockets but no reference to either eBPF link.
func TestControllerCrash(t *testing.T) {
	if name := os.Getenv("LINKLEASE_TEST_CHILD"); name != "" {
		require.NoError(t, linklease.Lease(name).Attach("ll0", time.Second))
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGKILL))
		return
	}
	p := network(t)
	exe, err := os.Executable()
	require.NoError(t, err)
	child := exec.CommandContext(t.Context(), exe, "-test.run=^TestControllerCrash$")
	child.Env = append(os.Environ(), "LINKLEASE_TEST_CHILD="+string(p.lease))
	output, err := child.CombinedOutput()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, syscall.SIGKILL, exit.Sys().(syscall.WaitStatus).Signal(), "%s", output)
	t.Cleanup(func() { require.NoError(t, p.lease.Detach()) })
	p.deliver(t, false)
	s, err := p.lease.Status()
	require.NoError(t, err)
	require.Equal(t, "active", s.State)
	time.Sleep(s.Remaining + 20*time.Millisecond)
	p.deliver(t, true)
}
