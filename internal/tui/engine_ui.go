// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"context"
	"fmt"

	"strings"
	"time"

	"llamatty/internal/engine"
	"llamatty/internal/profile"

	"github.com/gdamore/tcell/v2"
)

type engineEvent struct {
	label, path string
	done        bool
	err         error
}
type engineUI struct {
	explicit                string
	index                   int
	confirm, editing, first bool
	installing              context.CancelFunc
	events                  chan engineEvent
	label                   string
}

func (a *app) initLocal() {

	g, tuned, err := readGeneration(a.home)
	a.generation, a.tuned = g, tuned
	if err != nil {
		a.notice = "Invalid generation settings. Review settings (8)."
	}
	a.engine.explicit = a.cfg.server
	a.cfg.server, err = engine.ServerPath(a.engine.explicit)
	a.engine.first = err != nil && !a.server.remote
}
func (a *app) openEngine() {
	a.view = engineView
	a.input.clear()
	a.engine.index = 0
	a.engine.confirm = false
	a.engine.editing = false
	a.notice = ""
	if a.cfg.server != "" || a.state.external {
		a.engine.index = 3
	}
}
func (a *app) beginInstall() {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	events := make(chan engineEvent, 4)
	home := a.home
	a.engine.confirm = false
	a.engine.installing = cancel
	a.engine.events = events
	a.engine.label = "Starting installation"
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		p, err := engine.Install(ctx, home, func(s string) {
			select {
			case events <- engineEvent{label: s}:
			default:
			}
		})
		if ctx.Err() != nil && err != nil {
			err = ctx.Err()
		}
		select {
		case events <- engineEvent{done: true, path: p, err: err}:
		case <-a.ctx.Done():
		}
	}()
}
func (a *app) installed(ev engineEvent) {
	e := &a.engine
	if !ev.done {
		e.label = ev.label
		return
	}
	e.installing()
	e.installing = nil
	e.events = nil
	if ev.err != nil {
		a.notice = ev.err.Error()
		if ev.err == context.Canceled {
			a.notice = "Installation cancelled."
		}
		return
	}
	a.cfg.server = ev.path
	e.explicit = ""
	a.view = menuView
	a.notice = "Installed llama-server. Choose a GGUF (2) and start (3)."
}
func (a *app) engineKey(k *tcell.EventKey) {
	e := &a.engine
	key := k.Key()
	if e.installing != nil {
		if key == tcell.KeyEsc || key == tcell.KeyCtrlC {
			e.installing()
			e.label = "Cancelling"
		}
		return
	}
	a.notice = ""
	if e.editing {
		switch key {
		case tcell.KeyEsc:
		case tcell.KeyEnter:
			p, err := engine.Select(a.input.text(), a.home)
			if err != nil {
				a.notice = err.Error()
				return
			}
			if err = profile.Store(a.home, "server-path", []byte(p)); err != nil {
				a.notice = err.Error()
				return
			}
			a.cfg.server = p
			e.explicit = ""
			a.view = menuView
			a.notice = "Saved server location."
		case tcell.KeyCtrlU:
			a.input.clear()
			return
		default:
			a.input.key(k)
			return
		}
		a.input.clear()
		e.editing = false
		return
	}
	if e.confirm {
		switch {
		case key == tcell.KeyEsc || strings.EqualFold(string(k.Rune()), "n"):
			e.confirm = false
		case strings.EqualFold(string(k.Rune()), "y"):
			a.beginInstall()
		}
		return
	}
	switch key {
	case tcell.KeyUp:
		a.move(-1)
	case tcell.KeyDown:
		a.move(1)
	case tcell.KeyEsc:
		a.view = menuView
	case tcell.KeyEnter:
		switch e.index {
		case 0:
			if a.cfg.server != "" {
				a.notice = "Server already found. Choose another path to change it."
				return
			}
			if _, _, ok := engine.PackageInfo(); !ok && !engine.IntelMac {
				a.notice = "Choose a local build for " + engine.Platform
				return
			}
			e.confirm = true
		case 1:
			if a.state.pid != 0 {
				a.notice = "Stop the server before switching executables."
				return
			}
			e.editing = true
			a.input.selectValue(a.cfg.server)
		case 2:
			if a.state.pid != 0 {
				a.notice = "Stop the server before switching executables."
				return
			}
			p, err := engine.ServerPath("")
			if err != nil {
				a.cfg.server = ""
				a.notice = "No executable found. Choose a path or install."
				return
			}
			a.cfg.server = p
			e.explicit = ""
			a.notice = "Found " + p
			e.index = 3
		case 3:
			a.openRuntime()
		case 4:
			a.view = menuView
		}
	}
}

func (a *app) drawEngine(w, h int) {
	width := min(76, w-2)
	x := (w - width) / 2
	y := max(0, (h-20)/2)
	e := a.engine
	if h >= 21 {
		for j, s := range []string{"  _______", " /______/|", " |  o o ||   LLAMA.CPP   /   ENGINE SETUP", " |______|/"} {
			a.put(x+2, y+j, width-4, purple.Bold(true), s)
		}
		y += 5
	}
	a.box(x, y, width, 12, "Engine setup")
	put := func(row int, style tcell.Style, s string) { a.put(x+3, y+row, width-6, style, s) }
	state := "llama-server not found"
	style := amber
	if a.cfg.server != "" {
		state = "llama-server found"
		style = mint
	} else if a.state.external {
		state = "Using an external API"
		style = mint
	}
	put(1, style.Bold(true), state)
	sub := "Choose a local build or install one."
	if a.cfg.server != "" {
		sub = a.cfg.server
	} else if e.explicit != "" {
		sub = "Unavailable: " + e.explicit
	}
	for i, line := range wrap(sub, width-6) {
		if i > 1 {
			break
		}
		put(2+i, muted, line)
	}
	hint := "Up/Down Select   Enter Confirm   Esc Back"
	switch {
	case e.installing != nil:
		put(5, purple, e.label)
		put(7, text, loadingBar(a.frame, width-6))
		hint = "Esc Cancel installation"
	case e.confirm:
		suffix, size, _ := engine.PackageInfo()
		if engine.IntelMac {
			put(4, text, "Run brew install llama.cpp?")
			put(5, muted, "Uses Homebrew's prefix and network.")
		} else {
			put(4, text, fmt.Sprintf("Install %s / %.1f MB?", engine.Build, float64(size)/1e6))
			put(5, muted, "github.com/ggml-org/llama.cpp")
			put(6, muted, suffix+"  /  SHA-256 checked")
			put(7, muted, "To "+profile.Label(a.home)+"/engine/")
		}
		put(9, purple, "[Y] Install    [N] Cancel")
		hint = "Only Y starts the download."
	case e.editing:
		put(4, text, "Path to "+engine.ServerName()+" or its folder")
		a.inline(x+3, y+6, width-6, "> ")
		put(8, muted, "Only select software you trust.")
		hint = "Enter Save  Ctrl+U Clear  Esc"
	default:
		install := "Install llama.cpp  /  " + engine.Platform
		if a.cfg.server != "" {
			install = "Already installed"
		}
		if engine.IntelMac && a.cfg.server == "" {
			install = "Install via Homebrew"
		}
		for i, s := range []string{install, "Choose a server file or folder", "Search again", "Server settings [C]", "Back to main menu"} {
			st := text
			prefix := "   "
			if i == e.index {
				st = focus
				prefix = " > "
			}
			put(4+i, st, pad(prefix+s, width-6))
		}
		put(9, muted, "Downloads require confirmation.")
		put(10, muted, "GGUF models are installed separately.")
	}
	if width < 48 && !e.editing && !e.confirm && e.installing == nil {
		hint = "Up/Down   Enter   Esc Back"
	}
	if a.notice != "" {
		for j, line := range wrap(a.notice, width-2) {
			if y+12+j >= h-1 {
				break
			}
			a.put(x+1, y+12+j, width-2, amber, line)
		}
	}
	a.put(x+1, h-1, width-2, purple, hint)
}
