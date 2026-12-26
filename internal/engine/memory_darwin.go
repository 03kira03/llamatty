// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import "golang.org/x/sys/unix"

func SystemMemory() uint64 {
	bytes, _ := unix.SysctlUint64("hw.memsize")
	return bytes
}
