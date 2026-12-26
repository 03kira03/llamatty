// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"os"
	"strings"
	"testing"

	"llamatty/internal/engine"

	"github.com/gdamore/tcell/v2"
)

func TestSetupConsent(t *testing.T) {
	a, s := testApp(t)
	a.home = t.TempDir()
	t.Setenv("USERPROFILE", a.home)
	t.Setenv("HOME", a.home)
	a.cfg.server = ""
	a.engine.first = true
	a.finish(result{key: "poll", health: health{external: true, ready: true}})
	if a.view != menuView {
		t.Fatal("setup interrupted an external API")
	}
	a.engine.first = true
	a.finish(result{key: "poll"})
	a.draw()
	if a.view != engineView || !strings.Contains(snapshot(s), "Install") {
		t.Fatal(snapshot(s))
	}
	press(a, tcell.KeyEnter)
	if !a.engine.confirm || a.engine.installing != nil {
		t.Fatal("unexpected install")
	}
	press(a, tcell.KeyEnter)
	a.paste = true
	typeText(a, "y")
	a.paste = false
	press(a, tcell.KeyEsc)
	if a.engine.confirm || a.engine.installing != nil {
		t.Fatal("unsafe approval")
	}
	press(a, tcell.KeyEsc)
	a.begin("start")
	if a.view != engineView {
		t.Fatal("missing setup on retry")
	}
	press(a, tcell.KeyDown)
	press(a, tcell.KeyEnter)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	typeText(a, exe)
	press(a, tcell.KeyEnter)
	if a.view != menuView || a.cfg.server != exe {
		t.Fatal(a.notice)
	}
	if got, _ := engine.ServerPath(""); got != exe {
		t.Fatal(got)
	}
}

func TestASCIIMenu(t *testing.T) {
	a, s := testApp(t)
	a.cfg.model = "demo.gguf"
	a.cfg.server = "llama-server"
	a.draw()
	frame := snapshot(s)
	for _, want := range []string{"[8]  Generation settings", "[9]  Engine setup", "[0]  Exit", "/| /|", "Context 8192"} {
		if !strings.Contains(frame, want) {
			t.Fatal(want)
		}
	}
	for _, r := range frame {
		if r > 127 {
			t.Fatal("non-ASCII menu decoration", r)
		}
	}
	for _, view := range []view{settingsView, engineView} {
		for _, sz := range [][2]int{{38, 16}, {52, 18}, {80, 24}, {120, 42}} {
			s.SetSize(sz[0], sz[1])
			a.view = view
			a.draw()
			if !strings.Contains(snapshot(s), "Esc") {
				t.Fatal(snapshot(s))
			}
		}
	}
}
