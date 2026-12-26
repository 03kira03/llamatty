// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"os/exec"
	"syscall"
	"unsafe"
)

func Prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP, HideWindow: true}
}
func Terminate(cmd *exec.Cmd) error { return cmd.Process.Kill() }

var processMemory = syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

func ResidentMiB(pid int) uint64 {
	h, err := syscall.OpenProcess(0x1000, false, uint32(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	var counters struct {
		Size, PageFaultCount       uint32
		PeakWorkingSet, WorkingSet uintptr
		Other                      [6]uintptr
	}
	counters.Size = uint32(unsafe.Sizeof(counters))
	ok, _, _ := processMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size))
	if ok == 0 {
		return 0
	}
	return uint64(counters.WorkingSet) >> 20
}
