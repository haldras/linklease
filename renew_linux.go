// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package linklease

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/asm"
	"golang.org/x/sys/unix"
)

const (
	renewed = iota
	expired
	revoked
)

// A controller can be suspended between reading the clock and writing
// the map. Check the old deadline and set the new one in the same kernel
// invocation. The directory lock serialises writers across processes.
func pinRenewal(dir string, deadline *ebpf.Map) error {
	prog, err := ebpf.NewProgram(&ebpf.ProgramSpec{
		Name:    "ll_renew",
		Type:    ebpf.Syscall,
		Flags:   unix.BPF_F_SLEEPABLE,
		License: "Apache-2.0",
		Instructions: asm.Instructions{
			// The syscall context contains the requested duration in nanoseconds.
			asm.LoadMem(asm.R7, asm.R1, 0, asm.DWord),
			asm.LoadMapValue(asm.R6, deadline.FD(), 0),
			asm.FnKtimeGetBootNs.Call(),
			asm.LoadMem(asm.R1, asm.R6, 0, asm.DWord),
			asm.JEq.Imm(asm.R1, 0, "revoked"),
			asm.JGE.Reg(asm.R0, asm.R1, "expired"),
			asm.Add.Reg(asm.R0, asm.R7),
			asm.StoreMem(asm.R6, 0, asm.R0, asm.DWord),
			asm.Mov.Imm(asm.R0, renewed),
			asm.Return(),
			asm.Mov.Imm(asm.R0, expired).WithSymbol("expired"),
			asm.Return(),
			asm.Mov.Imm(asm.R0, revoked).WithSymbol("revoked"),
			asm.Return(),
		},
	})
	if err != nil {
		return fmt.Errorf("load renewal program: %w", err)
	}
	defer release(prog)
	return prog.Pin(filepath.Join(dir, "renew"))
}

func renew(dir string, ttl time.Duration) error {
	prog, err := ebpf.LoadPinnedProgram(filepath.Join(dir, "renew"), nil)
	if err != nil {
		return err
	}
	defer release(prog)
	code, err := prog.Run(&ebpf.RunOptions{Context: uint64(ttl)})
	if err != nil {
		return err
	}
	switch code {
	case renewed:
		return nil
	case expired:
		return ErrExpired
	case revoked:
		return ErrRevoked
	default:
		return fmt.Errorf("unexpected renewal result %d", code)
	}
}
