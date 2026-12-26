// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build darwin && cgo

package tui

// #cgo LDFLAGS: -framework CoreGraphics
// #include <CoreGraphics/CGEventSource.h>
// static int shiftPressed(void) {
//   return (CGEventSourceFlagsState(kCGEventSourceStateCombinedSessionState) & kCGEventFlagMaskShift) != 0;
// }
import "C"

// Terminal.app can send the same byte for Shift+Return and Return.
func shiftPressed() bool { return C.shiftPressed() != 0 }
