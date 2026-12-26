// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package integration_test

import (
	"testing"
	"time"

	"github.com/haldras/linklease"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vishvananda/netns"
)

func TestExpiry(t *testing.T) {
	p := network(t)
	p.attach(t, time.Minute)
	p.deliver(t, false)
	require.NoError(t, p.lease.Renew(100*time.Millisecond))
	time.Sleep(150 * time.Millisecond)
	p.deliver(t, true)
	s, err := p.lease.Status()
	require.NoError(t, err)
	assert.Equal(t, "expired", s.State)
	assert.GreaterOrEqual(t, s.Dropped, uint64(2))
	require.ErrorIs(t, p.lease.Renew(time.Minute), linklease.ErrExpired)
}

func TestRevocation(t *testing.T) {
	p := network(t)
	p.attach(t, time.Minute)
	p.deliver(t, false)
	require.NoError(t, p.lease.Revoke())
	p.deliver(t, true)
	require.ErrorIs(t, p.lease.Renew(time.Minute), linklease.ErrRevoked)
}

func TestDetach(t *testing.T) {
	p := network(t)
	require.NoError(t, p.lease.Attach("ll0", time.Minute))
	p.deliver(t, false)
	require.NoError(t, p.lease.Revoke())
	p.deliver(t, true)
	require.NoError(t, p.lease.Detach())
	p.deliver(t, false)
}

func TestDuplicateLease(t *testing.T) {
	p := network(t)
	p.attach(t, time.Minute)
	require.NoError(t, p.lease.Revoke())
	require.Error(t, p.lease.Attach("ll0", time.Minute))
	p.deliver(t, true)
}

func TestSharedLease(t *testing.T) {
	p := network(t)
	p.attach(t, time.Minute)
	require.NoError(t, netns.Set(p.right))
	// Both devices have the same name and may also have the same index.
	require.NoError(t, p.lease.Join("ll0"))
	require.Error(t, p.lease.Join("ll0"))
	p.deliver(t, false)
	require.NoError(t, p.lease.Revoke())
	p.deliver(t, true)
	require.ErrorIs(t, p.lease.Join("ll0"), linklease.ErrRevoked)
}

func TestConcurrentRenewAndRevoke(t *testing.T) {
	p := network(t)
	p.attach(t, time.Minute)
	done := make(chan error, 1)
	go func() { done <- p.lease.Renew(time.Minute) }()
	require.NoError(t, p.lease.Revoke())
	if err := <-done; err != nil {
		require.ErrorIs(t, err, linklease.ErrRevoked)
	}
	p.deliver(t, true)
}

func TestRenewalExtendsAccess(t *testing.T) {
	p := network(t)
	p.attach(t, 500*time.Millisecond)
	require.NoError(t, p.lease.Renew(time.Minute))
	time.Sleep(550 * time.Millisecond)
	p.deliver(t, false)
	s, err := p.lease.Status()
	require.NoError(t, err)
	assert.Equal(t, "active", s.State)
	assert.Greater(t, s.Remaining, 30*time.Second)
	assert.LessOrEqual(t, s.Remaining, time.Minute)
}
