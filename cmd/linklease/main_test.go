// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/haldras/linklease"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAttachDefaultsToInterfaceName(t *testing.T) {
	c, err := parse([]string{"attach", "tap0", "--ttl", "1m30s"})
	require.NoError(t, err)
	assert.Equal(t, command{op: "attach", lease: "tap0", iface: "tap0", ttl: 90 * time.Second}, c)
}

func TestNamedLease(t *testing.T) {
	c, err := parse([]string{"attach", "tap0", "--name=build", "--ttl=30s"})
	require.NoError(t, err)
	assert.Equal(t, linklease.Lease("build"), c.lease)
	assert.Equal(t, "tap0", c.iface)
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"attach", "tap0"}, {"renew", "tap0", "--ttl=0s"}, {"revoke", "tap0", "x"}, {"join", "a"}, {"unknown", "a"}, {"status", "a", "--ttl=1s"}} {
		var out, stderr bytes.Buffer
		assert.Equal(t, 2, run(args, &out, &stderr))
		assert.Empty(t, out.String())
		assert.Contains(t, stderr.String(), "Usage:")
	}
}

func TestHelp(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 0, run([]string{"--help"}, &out, io.Discard))
	assert.Equal(t, usage, out.String())
}

func TestRuntimeError(t *testing.T) {
	var out, stderr bytes.Buffer
	assert.Equal(t, 1, run([]string{"status", "../bad"}, &out, &stderr))
	assert.Empty(t, out.String())
	assert.NotEmpty(t, stderr.String())
}

func TestStatusJSON(t *testing.T) {
	var out bytes.Buffer
	c, err := parse([]string{"status", "job", "--json"})
	require.NoError(t, err)
	require.NoError(t, c.writeStatus(&out, linklease.Status{State: "expired", Dropped: 42}))
	assert.JSONEq(t, `{"lease":"job","state":"expired","remaining_ns":0,"dropped":42}`, out.String())
}

func FuzzTTL(f *testing.F) {
	for _, s := range []string{"1ns", "1m30s", "0", "-1h", "2562048h", "1.5s", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c, err := parse([]string{"renew", "job", "--ttl", s})
		d, parseErr := time.ParseDuration(s)
		if parseErr != nil || d <= 0 {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)
		assert.Equal(t, d, c.ttl)
	})
}
