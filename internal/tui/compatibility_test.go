// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llamatty/internal/engine"
	"llamatty/internal/testgguf"

	"github.com/gdamore/tcell/v2"
)

func TestPickerCompatibility(t *testing.T) {
	a, s := testApp(t)
	write := func(name string, b []byte) string {
		t.Helper()
		path := filepath.Join(a.cfg.modelsDir, name)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	first := write("a.gguf", testgguf.File("qwen3", 0, 1))
	write("b.gguf", nil)
	last := write("c.gguf", testgguf.File("new-arch", 0, 1))
	a.finish(result{key: "models"})
	waitForScan(t, a)
	for _, size := range [][2]int{{38, 16}, {80, 24}} {
		s.SetSize(size[0], size[1])
		a.draw()
		frame := snapshot(s)
		for _, want := range []string{"GGUF compatibility", "qwen3", "F32", "8192", "File checks passed", "Enter Select"} {
			if !strings.Contains(frame, want) {
				t.Fatalf("missing %s in %s", want, frame)
			}
		}
	}
	press(a, tcell.KeyDown)
	a.draw()
	press(a, tcell.KeyEnter)
	if !strings.Contains(snapshot(s), "invalid GGUF signature") || a.view != modelView || a.cfg.model != first || a.busy != "" {
		t.Fatal("broken file selected", snapshot(s))
	}
	press(a, tcell.KeyDown)
	a.draw()
	if !strings.Contains(snapshot(s), "untested architecture") {
		t.Fatal(snapshot(s))
	}
	press(a, tcell.KeyEnter)
	if a.cfg.model != last || a.busy != "back" {
		t.Fatal("unverified architecture blocked")
	}
}

func TestPickerStandaloneQwen2(t *testing.T) {
	a, screen := testApp(t)
	path := filepath.Join(a.cfg.modelsDir, "coder.gguf")
	if err := os.WriteFile(path, testgguf.File("qwen2", 0, 0), 0600); err != nil {
		t.Fatal(err)
	}
	a.finish(result{key: "models"})
	waitForScan(t, a)
	a.draw()
	if frame := snapshot(screen); !strings.Contains(frame, "File checks passed") {
		t.Fatal(frame)
	}
	press(a, tcell.KeyEnter)
	if a.view != menuView || a.cfg.model != path {
		t.Fatal(a.view, a.cfg.model, a.notice)
	}
}

func TestCompatibilityWarnings(t *testing.T) {
	c := modelCheck{info: engine.GGUFInfo{Arch: "qwen3", Context: 4096, Bytes: 2 << 30, Quant: "Q6_K"}, ram: 1 << 30}
	cfg := config{runtime: defaultRuntime(), contextSize: 8192}
	notes := strings.Join(c.warnings(cfg), " ")
	for _, want := range []string{"RAM", "context", "template"} {
		if !strings.Contains(notes, want) {
			t.Error("missing", want, notes)
		}
	}
	cfg.runtime.Mode = "embeddings"
	if strings.Contains(strings.Join(c.warnings(cfg), " "), "template") {
		t.Fatal("embeddings do not require a chat template")
	}
}
