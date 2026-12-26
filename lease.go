// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

// Package linklease limits network access on Linux interfaces to a renewable
// lease. The kernel checks the deadline on both ingress and egress.
package linklease

import (
	"errors"
	"fmt"
	"time"
)

// Lease names a group of interfaces sharing a deadline in the same bpffs.
// Names are independent of network namespaces. Use a fresh name per workload.
type Lease string

// Status describes a lease at the time of the read.
type Status struct {
	State     string // active, expired or revoked
	Remaining time.Duration
	Dropped   uint64 // aggregate drops in both directions since attachment
}

var (
	ErrExpired = errors.New("lease expired")
	ErrRevoked = errors.New("lease revoked")
	ErrTTL     = errors.New("ttl must be positive")
)

func (l Lease) validate() error {
	if len(l) == 0 || len(l) > 64 || l == "." || l == ".." {
		return fmt.Errorf("invalid lease name %q", l)
	}
	for _, c := range l {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' {
			continue
		}
		return fmt.Errorf("invalid character %q in lease name", c)
	}
	return nil
}

// Attach creates the lease on iface in the calling thread's network namespace.
// Bring the interface up only after Attach succeeds.
func (l Lease) Attach(iface string, ttl time.Duration) error {
	if ttl <= 0 {
		return ErrTTL
	}
	return l.withLock(func(dir string) error { return attach(dir, iface, ttl) })
}

// Join adds an interface to an active lease without changing the deadline.
func (l Lease) Join(iface string) error {
	return l.withLock(func(dir string) error { return join(dir, iface) })
}

// Renew sets a fresh deadline relative to now. Expiry and revocation are final.
func (l Lease) Renew(ttl time.Duration) error {
	if ttl <= 0 {
		return ErrTTL
	}
	return l.withLock(func(dir string) error { return update(dir, ttl) })
}

// Revoke blocks traffic on every member of the lease. The filters stay attached.
func (l Lease) Revoke() error {
	return l.withLock(func(dir string) error { return update(dir, 0) })
}

// Status reads the lease's remaining duration and drop counter.
func (l Lease) Status() (Status, error) {
	var s Status
	err := l.withLock(func(dir string) error {
		var err error
		s, err = status(dir)
		return err
	})
	return s, err
}

// Detach removes all the lease's filters, restoring normal traffic even
// after revocation. Take the interfaces down first to keep them isolated.
func (l Lease) Detach() error {
	return l.withLock(detach)
}

func active(now, deadline uint64) error {
	switch {
	case deadline == 0:
		return ErrRevoked
	case now >= deadline:
		return ErrExpired
	default:
		return nil
	}
}

func snapshot(now, deadline, dropped uint64) Status {
	s := Status{Dropped: dropped}
	switch active(now, deadline) {
	case ErrRevoked:
		s.State = "revoked"
	case ErrExpired:
		s.State = "expired"
	default:
		s.State = "active"
		s.Remaining = time.Duration(deadline - now)
	}
	return s
}
