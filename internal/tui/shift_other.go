// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !darwin || !cgo

package tui

func shiftPressed() bool { return false }
