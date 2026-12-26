// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package linklease

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/asm"
	"github.com/cilium/ebpf/link"
)

// Each map is a single 64-bit word. Direct array references let the verifier
// check the addresses at load time. The fast path never parses a packet.
func filter(deadline, drops *ebpf.Map, direction ebpf.AttachType) *ebpf.ProgramSpec {
	const (
		tcxNext = -1 // let subsequent filters decide
		tcxDrop = 2
	)
	return &ebpf.ProgramSpec{
		Name:       "linklease",
		Type:       ebpf.SchedCLS,
		AttachType: direction,
		License:    "Apache-2.0",
		Instructions: asm.Instructions{
			asm.LoadMapValue(asm.R6, deadline.FD(), 0),
			asm.FnKtimeGetBootNs.Call(),
			asm.LoadMem(asm.R1, asm.R6, 0, asm.DWord),
			asm.JLT.Reg(asm.R0, asm.R1, "allow"),

			asm.LoadMapValue(asm.R1, drops.FD(), 0),
			asm.Mov.Imm(asm.R2, 1),
			asm.StoreXAdd(asm.R1, asm.R2, asm.DWord),
			asm.Mov.Imm(asm.R0, tcxDrop),
			asm.Return(),

			asm.Mov.Imm(asm.R0, tcxNext).WithSymbol("allow"),
			asm.Return(),
		},
	}
}

func pinFilter(path string, index int, direction ebpf.AttachType, deadline, drops *ebpf.Map) error {
	prog, err := ebpf.NewProgram(filter(deadline, drops, direction))
	if err != nil {
		return fmt.Errorf("load %s: %w", direction, err)
	}
	defer release(prog)
	hook, err := link.AttachTCX(link.TCXOptions{Interface: index, Program: prog, Attach: direction, Anchor: link.Head()})
	if err != nil {
		return fmt.Errorf("attach %s: %w", direction, err)
	}
	defer release(hook)
	return hook.Pin(path)
}

func bind(dir string, index int, cookie uint64, deadline, drops *ebpf.Map) error {
	prefix := filepath.Join(dir, fmt.Sprintf("net%d_if%d", cookie, index))
	if err := pinFilter(prefix+"_in", index, ebpf.AttachTCXIngress, deadline, drops); err != nil {
		return err
	}
	if err := pinFilter(prefix+"_out", index, ebpf.AttachTCXEgress, deadline, drops); err != nil {
		return errors.Join(err, os.Remove(prefix+"_in"))
	}
	return nil
}

func unhook(path string) error {
	hook, err := link.LoadPinnedLink(path, nil)
	if err != nil {
		return err
	}
	defer release(hook)
	return hook.Detach()
}
