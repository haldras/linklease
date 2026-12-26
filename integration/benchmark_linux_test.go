// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package integration_test

import (
	"testing"
	"time"
)

func BenchmarkRenew(b *testing.B) {
	p := network(b)
	p.attach(b, time.Minute)
	b.ReportAllocs()
	for b.Loop() {
		if err := p.lease.Renew(time.Minute); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUDP(b *testing.B) {
	for _, name := range []string{"plain", "leased"} {
		b.Run(name, func(b *testing.B) {
			p := network(b)
			if name == "leased" {
				p.attach(b, time.Hour)
			}
			p.deliver(b, false)
			if err := p.server.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
				b.Fatal(err)
			}
			var payload [64]byte
			b.SetBytes(int64(len(payload)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := p.client.Write(payload[:]); err != nil {
					b.Fatal(err)
				}
				if _, err := p.server.Read(payload[:]); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
