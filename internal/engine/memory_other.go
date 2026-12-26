// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows && !linux && !darwin

package engine

func SystemMemory() uint64 { return 0 }
