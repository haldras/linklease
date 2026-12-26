// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package linklease

import "testing"

func BenchmarkStatus(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		snapshot(123, 456, 7)
	}
}
