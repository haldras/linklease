// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package linklease

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLeaseName(t *testing.T) {
	for _, name := range []Lease{"tap0", "ci-3", "eth0.47", "job_2"} {
		require.NoError(t, name.validate())
	}
	for _, name := range []Lease{"", ".", "..", "../x", "a/b", "a@b", "abc\x00"} {
		require.Error(t, name.validate())
	}
}

func TestInvalidLifetime(t *testing.T) {
	for _, ttl := range []time.Duration{0, -1, math.MinInt64} {
		require.ErrorIs(t, Lease("tap0").Attach("tap0", ttl), ErrTTL)
		require.ErrorIs(t, Lease("tap0").Renew(ttl), ErrTTL)
	}
}

func TestDeadline(t *testing.T) {
	for _, tt := range []struct {
		name string
		end  uint64
		want Status
		err  error
	}{
		{"revoked", 0, Status{"revoked", 0, 7}, ErrRevoked},
		{"before", 101, Status{"active", time.Nanosecond, 7}, nil},
		{"exact", 100, Status{"expired", 0, 7}, ErrExpired},
		{"after", 99, Status{"expired", 0, 7}, ErrExpired},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.ErrorIs(t, active(100, tt.end), tt.err)
			assert.Equal(t, tt.want, snapshot(100, tt.end, 7))
		})
	}
}
