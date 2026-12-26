// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"fmt"
	"strings"

	"llamatty/internal/engine"
)

type modelCheck struct {
	path string
	info engine.GGUFInfo
	ram  uint64
	err  error
}

// Read each highlighted file once. A rescan or a new selection invalidates
// the preview. The server worker always rechecks the file before starting.
func (a *app) inspect(path string) modelCheck {
	if a.check.path != path {
		info, err := engine.InspectGGUF(path)
		a.check = modelCheck{path, info, engine.SystemMemory(), err}
	}
	return a.check
}

func (c modelCheck) warnings(cfg config) []string {
	m := c.info
	var notes []string
	if c.ram > 0 && m.Bytes >= c.ram {
		notes = append(notes, "weights >= RAM")
	}
	if m.Context > 0 && uint64(cfg.contextSize) > m.Context {
		notes = append(notes, "context exceeds training")
	}
	if cfg.runtime.Mode == "chat" {
		if !m.ChatTemplate {
			notes = append(notes, "no embedded chat template")
		}
		switch m.Arch {
		case "llama", "qwen2", "qwen3", "gemma3":
		default:
			notes = append(notes, "untested architecture")
		}
	}
	if m.Quant == "" || m.UnknownTensor {
		notes = append(notes, "unknown format")
	}
	return notes
}

func formatBytes(n uint64) string {
	if n == 0 {
		return "n/a"
	}
	if n < 1<<30 {
		return fmt.Sprintf("%.0f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
}

func (a *app) compatibility(w, h int, c modelCheck) {
	y := h - 11
	a.box(1, y, w-2, 9, "GGUF compatibility")
	line := func(row int, label, value string) {
		a.put(3, y+row, 10, muted, label)
		a.put(14, y+row, w-17, text, value)
	}
	if c.err != nil {
		a.put(3, y+1, w-6, amber.Bold(true), "[!] Cannot use this file")
		for i, s := range wrap(c.err.Error(), w-6) {
			if i >= 4 {
				break
			}
			a.put(3, y+3+i, w-6, text, s)
		}
		return
	}
	m := c.info
	quant := m.Quant
	if quant == "" {
		quant = "?"
	}
	params := fmt.Sprintf("%.0fM", float64(m.Parameters)/1e6)
	if m.Parameters >= 1e9 {
		params = fmt.Sprintf("%.2fB", float64(m.Parameters)/1e9)
	}
	line(1, "Model", fmt.Sprintf("%s  %s  %s", m.Arch, params, quant))
	size := fmt.Sprintf("v%d / %s", m.Version, formatBytes(m.Bytes))
	if m.Parts > 1 {
		size += fmt.Sprintf(" / %d parts", m.Parts)
	}
	line(2, "GGUF", size)
	ctx := "unknown"
	if m.Context != 0 {
		ctx = fmt.Sprint(m.Context)
	}
	line(3, "Context", fmt.Sprintf("%d / %s trained", a.cfg.contextSize, ctx))
	template := "missing"
	if m.ChatTemplate {
		template = "present"
	}
	line(4, "Template", template)
	gpu := "GPU layers " + a.cfg.runtime.Layers
	if a.cfg.runtime.Layers == "0" {
		gpu = "CPU only"
	}
	line(5, "Total RAM", formatBytes(c.ram)+" / "+gpu)
	if notes := c.warnings(a.cfg); len(notes) > 0 {
		for i, s := range wrap("Review  "+strings.Join(notes, ", "), w-6) {
			if i >= 2 {
				break
			}
			a.put(3, y+6+i, w-6, amber, s)
		}
		if len(notes) == 1 && !m.ChatTemplate && a.cfg.runtime.Mode == "chat" {
			a.put(3, y+7, w-6, muted, "The server may use a fallback.")
		}
	} else {
		a.put(3, y+6, w-6, mint.Bold(true), "[OK] File checks passed")
		a.put(3, y+7, w-6, muted, "Start server to verify runtime support.")
	}
}
