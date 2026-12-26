// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package linklease

import (
	"errors"
	"time"
)

var unsupported = errors.New("linklease requires Linux with TCX support")

func (l Lease) withLock(_ func(string) error) error {
	if err := l.validate(); err != nil {
		return err
	}
	return unsupported
}
func attach(string, string, time.Duration) error { return unsupported }
func join(string, string) error                  { return unsupported }
func revoke(string) error                        { return unsupported }
func renew(string, time.Duration) error          { return unsupported }
func status(string) (Status, error)              { return Status{}, unsupported }
func detach(string) error                        { return unsupported }
