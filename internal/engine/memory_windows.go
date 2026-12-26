// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func SystemMemory() uint64 {
	var s struct {
		Size, Load uint32
		TotalPhys  uint64
		Other      [6]uint64
	}
	s.Size = uint32(unsafe.Sizeof(s))
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	if ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&s))); ok == 0 {
		return 0
	}
	return s.TotalPhys
}
