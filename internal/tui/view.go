// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

var (
	purple = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xb394ff))
	text   = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xe4ddff))
	muted  = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xa6a0be))
	rule   = tcell.StyleDefault.Foreground(tcell.NewHexColor(0x8761d4))
	focus  = tcell.StyleDefault.Foreground(tcell.NewHexColor(0x20172e)).Background(tcell.NewHexColor(0xceb5ff)).Bold(true)
	mint   = tcell.StyleDefault.Foreground(tcell.NewHexColor(0x69dfb4))
	amber  = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xffc982))
)

// Hand-lettered ASCII art uses single-cell glyphs on all supported terminals.
var llamaArt = []string{
	"    /| /|     +",
	"   / '  |  .",
	"  ( o   |      ,",
	"   `--. `~~~~~'/",
	"      | .---. |",
	"      |_|   |_|",
}
var lettering = []string{
	"    __    __    ___    __  ______    _____________  __",
	"   / /   / /   /   |  /  |/  /   |  /_  __/_  __/\\ \\/ /",
	"  / /   / /   / /| | / /|_/ / /| |   / /   / /    \\  /",
	" / /___/ /___/ ___ |/ /  / / ___ |  / /   / /     / /",
	"/_____/_____/_/  |_/_/  /_/_/  |_| /_/   /_/     /_/",
}

func loadingBar(frame, n int) string {
	n = max(8, n)
	length := n - 6
	pos := frame % (2 * length)
	if pos > length {
		pos = 2*length - pos
	}
	return "[" + strings.Repeat(".", pos) + "===>" + strings.Repeat(".", length-pos) + "]"
}

func (a *app) banner(x, y, width int) {
	left := x + max(0, (width-74)/2)
	for i, r := range llamaArt {
		a.put(left, y+i, 16, purple.Bold(true), r)
	}
	if width >= 74 {
		for i, s := range lettering {
			a.put(left+19, y+i, 34, purple.Bold(true), s[:34])
			a.put(left+53, y+i, 22, text.Bold(true), s[34:])
		}
	} else {
		a.put(left+19, y+2, width-20, purple.Bold(true), "L L A M A  T T Y")
	}
	label := "llama.cpp found"
	if a.cfg.server == "" {
		label = "Engine setup [9]"
	}
	if a.state.external {
		label = "External server"
	}
	a.put(left+19, y+5, width-21, muted, "v"+version+"   /   "+label)
}
func (a *app) put(x, y, width int, style tcell.Style, s string) {
	w, h := a.s.Size()
	if y >= 0 && y < h && x >= 0 && x < w && width > 0 {
		a.s.PutStrStyled(x, y, clip(s, min(w-x, width)), style)
	}
}

func pad(s string, w int) string {
	s = clip(s, w)
	return s + strings.Repeat(" ", max(0, w-cells(s)))
}

func (a *app) box(x, y, w, h int, title string) {
	a.put(x, y, w, rule, "+"+strings.Repeat("-", w-2)+"+")
	a.put(x+2, y, w-4, purple.Bold(true), " "+title+" ")
	for r := 1; r < h-1; r++ {
		a.put(x, y+r, 1, rule, "|")
		a.put(x+w-1, y+r, 1, rule, "|")
	}
	a.put(x, y+h-1, w, rule, "+"+strings.Repeat("-", w-2)+"+")
}

func (a *app) draw() {
	w, h := a.s.Size()
	a.s.Clear()
	a.s.HideCursor()
	if w < 38 || h < 16 {
		a.put(0, 0, w, purple, "Resize to 38 x 16 or larger")
	} else {
		switch a.view {
		case menuView:
			a.menu(w, h)
		case modelView, pathView:
			a.picker(w, h)
		case chatView:
			a.chat(w, h)
		case runtimeView:
			a.drawRuntime(w, h)
		case apiModelsView:
			a.put(2, 0, w-4, purple, "API models / Select an ID for new requests")
			first := max(0, a.modelIndex-h+5)
			for i := first; i < len(a.apiIDs) && i < first+h-4; i++ {
				st := text
				if i == a.modelIndex {
					st = focus
				}
				a.put(2, 2+i-first, w-4, st, pad(" "+a.apiIDs[i], w-4))
			}
			a.put(2, h-1, w-4, muted, "Up/Down  Enter Select  Esc Back")
		case settingsView:
			a.drawSettings(w, h)
		case engineView:
			a.drawEngine(w, h)
		case logView:
			a.logs(w, h)
		}
	}
	a.s.Show()
}

func (a *app) menu(w, h int) {
	width := min(86, w-2)
	x := (w - width) / 2
	y := max(0, (h-24)/2)
	if h >= 24 && width >= 42 {
		a.banner(x, y, width)
		y += 6
	} else if h >= 19 {
		a.put(x+1, y, width-2, purple.Bold(true), "/\\_/\\   LlamaTTY    v"+version)
		y++
	}
	ctx := fmt.Sprintf("Context %d", a.cfg.contextSize)
	if a.state.external {
		ctx = "External"
	}
	server, api := a.stateText()
	if h >= 18 {
		scope := "Local"
		if a.server.remote {
			scope = "Remote"
			ctx = "External"
		} else if a.cfg.runtime.Listen != "" {
			scope = "LAN"
		}
		if a.cfg.runtime.Mode != "chat" {
			scope += " / " + a.cfg.runtime.Mode
		}
		a.box(x, y, width, 5, scope+" / "+ctx)
		if width >= 54 {
			label := a.server.addr
			if a.server.remote {
				label = a.server.base
			}
			label = " " + clip(label, width-7-len(scope)-len(ctx)-4) + " "
			a.put(x+width-2-len(label), y, len(label), muted, label)
		}
		for i, s := range []string{"Model", "Server", "API"} {
			a.put(x+3, y+i+1, 7, muted, s)
		}
		a.put(x+12, y+1, width-14, text, a.modelName())
		style := text
		if a.state.pid == 0 && !a.state.external && a.busy == "" {
			style = muted
		}
		if a.state.ready && a.busy == "" {
			style = mint
		}
		a.put(x+12, y+2, width-14, style, server)
		if a.busy != "" || a.loading() {
			label := ""
			if a.busy == "" && width > 46 {
				label = api + "  "
			}
			api = label + loadingBar(a.frame, min(32, width-14-cells(label)))
			style = purple
		}
		a.put(x+12, y+3, width-14, style, api)
		y += 4
	} else {
		a.put(x+1, y, width-2, purple.Bold(true), "LlamaTTY  /  "+a.modelName())
		a.put(x+1, y+1, width-2, text, server+"  "+api)
		y += 2
	}
	a.box(x, y, width, len(actions)+2, "Menu")
	items := []string{"Open chat", "Choose GGUF model", "Start API server", "Stop API server", "Restart API server", "Check server status", "View server log", "Generation settings", "Engine setup", "Exit"}
	if a.state.rss > 0 && !a.server.router {
		a.put(x+width-18, y, 16, muted, fmt.Sprintf(" RSS %d MiB ", a.state.rss))
	}
	if a.cfg.runtime.Mode == "embeddings" {
		items[0] = "Create embeddings"
	}
	if a.cfg.runtime.Mode == "rerank" {
		items[0] = "Rank documents"
	}
	if (a.server.router && a.state.ready) || a.state.external {
		items[1] = "Choose API model"
	}
	if a.state.pid != 0 {
		items[9] = "Stop server and exit"
	}
	for i, item := range items {
		st := text
		marker := "  "
		if i == a.menuIndex {
			marker = "> "
			st = focus
		}
		prefix := fmt.Sprintf(" %s[%d]  ", marker, (i+1)%len(items))
		line := prefix + item
		if width >= 60 {
			desc := actions[i]
			if i == 0 && !a.state.ready {
				desc = "Start server first"
			}
			if i == 7 && a.tuned {
				desc = fmt.Sprintf("T %.2f / P %.2f", a.generation.Temp, a.generation.TopP)
			}
			if i == 8 && a.cfg.server == "" {
				desc = "Locate / install"
			}
			a.put(x+2, y+i+1, width-4, st, pad(line, width-4))
			hintStyle := muted
			if i == a.menuIndex {
				hintStyle = focus
			}
			a.put(x+width-4-len(desc), y+i+1, len(desc), hintStyle, desc)
		} else {
			a.put(x+2, y+i+1, width-4, st, pad(line, width-4))
		}
	}
	y += len(actions) + 2
	if a.notice != "" {
		a.put(x+1, y, width-2, amber, a.notice)
	}
	if a.busy != "" {
		return
	}
	hint := "Enter  C Settings  "
	if width >= 60 {
		hint = "Up/Down Select   Enter Open   [C] Server settings   "
	}
	a.put(x+1, h-1, width-2, muted, hint)
	a.inline(x+1+cells(hint), h-1, width-2-cells(hint), "> ")
}
func (a *app) inline(x, y, w int, label string) {
	a.put(x, y, w, purple, label)
	x += cells(label)
	w -= cells(label)
	if w < 2 {
		return
	}
	pre := strings.ReplaceAll(string(a.input.value[:a.input.cursor]), "\t", " ")
	used := cells(pre)
	if used >= w {
		it := uniseg.NewGraphemes(pre)
		for used >= w && it.Next() {
			used -= it.Width()
		}
		_, offset := it.Positions()
		pre = pre[offset:]
	}
	remaining := string(a.input.value[a.input.cursor:])
	style := text
	if a.input.fresh {
		style = focus
	}
	a.put(x, y, w, style, pre+clip(remaining, w-used))
	a.s.ShowCursor(x+used, y)
}

func (a *app) picker(w, h int) {
	a.put(2, 0, w-4, purple.Bold(true), "Models  /  GGUF")
	a.put(2, 1, w-4, muted, a.cfg.modelsDir)
	if a.view == pathView {
		a.put(2, 4, w-4, text, "Enter the full path to a .gguf file")
		a.inline(2, 6, w-4, "> ")
		a.put(2, h-1, w-4, purple, "Enter  Inspect    Esc  Cancel")
	} else {
		a.page = h - 6
		if len(a.files) > 0 {
			a.page -= 9
			if a.modelIndex < len(a.files) {
				a.compatibility(w, h, a.inspect(a.files[a.modelIndex]))
			}
		}
		first := max(0, a.modelIndex-a.page+1)
		for i := first; i <= len(a.files) && i < first+a.page; i++ {
			name := "+  Open a GGUF file by path"
			if i < len(a.files) {
				name = filepath.Base(a.files[i])
			}
			style := text
			if i == a.modelIndex {
				style = focus
				name = "> " + name
			} else {
				name = "  " + name
			}
			a.put(2, 3+i-first, w-4, style, pad(" "+name, w-4))
		}
		if len(a.files) == 0 {
			a.put(2, 6, w-4, muted, "No models found in this directory.")
			a.put(2, 7, w-4, muted, "Press Enter to open a local file.")
		}
		hint := "Up/Down  Enter Select  R Scan  O Open  Esc Back"
		if w < 53 {
			hint = "Enter Select  R Scan  O Open  Esc"
		}
		a.put(2, h-1, w-4, purple, hint)
	}
	a.put(2, h-2, w-4, amber, a.notice)
}

func (a *app) logs(w, h int) {
	a.box(1, 0, w-2, h-1, "Server log")
	lines := wrap(a.server.log.text(), w-6)
	if len(lines) == 1 && lines[0] == "" {
		lines[0] = "No output from a managed server yet."
	}
	a.page = h - 3
	a.updateScroll(len(lines))
	first := a.distance - a.scroll
	for i := first; i < len(lines) && i < first+a.page; i++ {
		a.put(3, i-first+1, w-6, text, lines[i])
	}
	a.put(2, h-1, w-4, purple, "Up/Down Scroll  PgUp/PgDn  Esc")
}

// Keep the first visible line steady when new output arrives during scrolling.
func (a *app) updateScroll(lines int) {
	distance := max(0, lines-a.page)
	if a.scroll > 0 {
		a.scroll = max(0, distance-(a.distance-a.scroll))
	}
	a.distance = distance
}

func (a *app) chat(w, h int) {
	title := "LlamaTTY   /   " + a.modelName()
	if a.server.remote {
		title = "LlamaTTY / REMOTE " + a.server.base + " / " + a.modelName()
	}
	a.put(2, 0, w-4, purple.Bold(true), title)
	divider := strings.Repeat("-", w-2)
	a.put(1, 1, w-2, rule, divider)
	rows := wrap(a.input.text(), w-7)
	pre := wrap(string(a.input.value[:a.input.cursor]), w-7)
	caret := len(pre) - 1
	field := min(max(3, len(rows)), min(8, h/3))
	first := max(0, caret-field+1)
	bottom := h - field - 4
	a.page = bottom - 2
	type line struct {
		style tcell.Style
		s     string
	}
	var lines []line
	for i, m := range a.messages {
		if m.Role == "assistant" {
			lines = append(lines, line{purple.Bold(true), "> Assistant"})
		} else {
			lines = append(lines, line{mint.Bold(true), "> You"})
		}
		for _, p := range a.media[i] {
			lines = append(lines, line{muted, "[Attached] " + p.Name})
		}
		for _, s := range wrap(m.Content, w-4) {
			lines = append(lines, line{text, s})
		}
		lines = append(lines, line{})
	}
	if len(lines) == 0 {
		if a.page >= 9 {
			for _, r := range llamaArt {
				lines = append(lines, line{purple, r})
			}
			lines = append(lines, line{})
		}
		welcome := "Start a conversation or type / for commands."
		switch a.cfg.runtime.Mode {
		case "embeddings":
			welcome = "Enter text to preview its embedding."
		case "rerank":
			welcome = "Query first, then one document per line. Ctrl+J adds a line."
		}
		for _, s := range wrap(welcome, w-4) {
			lines = append(lines, line{muted, s})
		}
	}
	a.updateScroll(len(lines))
	start := a.distance - a.scroll
	for i := start; i < len(lines) && i < start+a.page; i++ {
		a.put(2, 2+i-start, w-4, lines[i].style, lines[i].s)
	}
	status := a.notice
	if a.cancel != nil {
		status = "Generating" + strings.Repeat(".", a.frame/6%4) + "  /  Ctrl+C to stop"
	}
	if a.scroll > 0 {
		status = fmt.Sprintf("Up %d lines  /  End to follow   %s", a.scroll, status)
	}
	a.put(2, bottom, w-4, purple, status)
	a.put(1, bottom+1, w-2, rule, divider)
	for i := first; i < len(rows) && i < first+field; i++ {
		if i == 0 {
			a.put(2, bottom+2+i-first, 1, purple, ">")
		}
		a.put(4, bottom+2+i-first, w-6, text, rows[i])
	}
	if a.input.text() == "/" {
		n := min(len(commands), a.page)
		from := max(0, a.slashIndex-n+1)
		for j := 0; j < n; j++ {
			cmd := commands[from+j]
			style := text
			if a.slashIndex == from+j {
				style = focus
			}
			a.put(1, bottom-n+j, w-2, style, pad(fmt.Sprintf("  %-10s %s", cmd[0], cmd[1]), w-2))
		}
	}
	a.put(1, h-2, w-2, rule, divider)
	footer := "Enter Send   / Commands   Esc Back"
	if w >= 65 {
		footer = "Enter Send   Shift+Enter / Ctrl+J New line   / Menu   Esc Back"
	}
	if w >= 80 {
		footer = "Enter Send  Shift+Enter / Ctrl+J New line  / Commands  PgUp/Dn Scroll  Esc"
	}
	a.put(1, h-1, w-2, muted, footer)
	a.s.ShowCursor(4+cells(pre[caret]), bottom+2+caret-first)
}
