// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"llamatty/internal/profile"

	"github.com/gdamore/tcell/v2"
)

type generation struct {
	Temp     float64 `json:"temperature"`
	TopP     float64 `json:"top_p"`
	TopK     int     `json:"top_k"`
	MinP     float64 `json:"min_p"`
	Penalty  float64 `json:"repeat_penalty"`
	Limit    int     `json:"max_tokens,omitempty"`
	Seed     int     `json:"seed"`
	Thinking bool    `json:"thinking"`
	Prompt   string  `json:"-"` // Session only. Never persist user text.
}

var defaults = generation{Temp: 0.8, TopP: 0.95, TopK: 40, MinP: 0.05, Penalty: 1, Seed: -1}

type control struct {
	title, hint  string
	lo, hi, step float64
}

var controls = []control{
	{"Temperature", "Lower values make replies more predictable.", 0, 2, .05},
	{"Top P", "Keep the most likely tokens up to this probability mass.", .01, 1, .05},
	{"Top K", "Number of candidate tokens. 0 disables the filter.", 0, 10000, 1},
	{"Min P", "Ignore unlikely tokens relative to the best candidate.", 0, 1, .01},
	{"Repeat penalty", "1 disables the penalty. Higher values reduce repetition.", .1, 3, .05},
	{"Max tokens", "Maximum reply length. 0 uses the server limit.", 0, 1048576, 128},
	{"Seed", "-1 chooses a random seed for each reply.", -1, 2147483647, 1},
	{"Thinking", "Request reasoning when supported by the model template.", 0, 1, 1},
	{"System prompt", "Instructions for this session only. Never saved to disk.", 0, 0, 0},
}

const (
	thinkingIndex = 7
	promptIndex   = 8
	applyIndex    = 9
	resetIndex    = 10
	settingsFile  = "generation.json"
)

type settingsEditor struct {
	draft   generation
	index   int
	editing bool
}

func (g generation) number(i int) float64 {
	return []float64{g.Temp, g.TopP, float64(g.TopK), g.MinP, g.Penalty, float64(g.Limit), float64(g.Seed)}[i]
}
func (g generation) value(i int) string {
	if i == promptIndex {
		return g.Prompt
	}
	if i == thinkingIndex {
		if g.Thinking {
			return "On"
		}
		return "Off"
	}
	return strconv.FormatFloat(g.number(i), 'f', -1, 64)
}
func (g *generation) set(i int, value string) error {
	if i == promptIndex {
		if len([]rune(value)) > 4096 {
			return errors.New("System prompt limit is 4096 characters.")
		}
		g.Prompt = strings.TrimSpace(value)
		return nil
	}
	c := controls[i]
	n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(n) || n < c.lo || n > c.hi || (c.step >= 1 && math.Trunc(n) != n) {
		kind := "a number"
		if c.step >= 1 {
			kind = "an integer"
		}
		return fmt.Errorf("Enter %s from %g to %g.", kind, c.lo, c.hi)
	}
	switch i {
	case 0:
		g.Temp = n
	case 1:
		g.TopP = n
	case 2:
		g.TopK = int(n)
	case 3:
		g.MinP = n
	case 4:
		g.Penalty = n
	case 5:
		g.Limit = int(n)
	case 6:
		g.Seed = int(n)
	}
	return nil
}
func readGeneration(home string) (generation, bool, error) {
	if home == "" {
		return defaults, false, nil
	}
	data, err := os.ReadFile(filepath.Join(profile.Dir(home), settingsFile))
	if os.IsNotExist(err) {
		return defaults, false, nil
	}
	if err != nil {
		return defaults, false, err
	}
	g := defaults
	if err = json.Unmarshal(data, &g); err != nil {
		return defaults, false, err
	}
	for i := 0; i < thinkingIndex; i++ {
		if err = g.set(i, g.value(i)); err != nil {
			return defaults, false, err
		}
	}
	return g, true, nil
}

func (a *app) openSettings() {
	a.view = settingsView
	a.settings = settingsEditor{draft: a.generation}
	a.notice = ""
	a.input.clear()
}
func (a *app) settingsKey(k *tcell.EventKey) {
	e := &a.settings
	i := e.index
	key := k.Key()
	if e.editing {
		switch key {
		case tcell.KeyEsc:
		case tcell.KeyEnter:
			if err := e.draft.set(i, a.input.text()); err != nil {
				a.notice = err.Error()
				return
			}
		case tcell.KeyCtrlU:
			a.input.clear()
			return
		default:
			a.input.key(k)
			return
		}
		e.editing = false
		a.input.clear()
		a.notice = ""
		return
	}
	a.notice = ""
	switch key {
	case tcell.KeyEsc:
		a.view = menuView
		a.settings = settingsEditor{}
		return
	case tcell.KeyUp:
		a.move(-1)
	case tcell.KeyDown:
		a.move(1)
	case tcell.KeyHome:
		e.index = 0
	case tcell.KeyEnd:
		e.index = applyIndex
	case tcell.KeyLeft, tcell.KeyRight:
		if i == thinkingIndex {
			e.draft.Thinking = !e.draft.Thinking
			return
		}
		if i >= thinkingIndex {
			return
		}
		c := controls[i]
		n := e.draft.number(i)
		if key == tcell.KeyLeft {
			n -= c.step
		} else {
			n += c.step
		}
		n = math.Min(c.hi, math.Max(c.lo, n))
		_ = e.draft.set(i, strconv.FormatFloat(n, 'f', 2, 64))
	case tcell.KeyEnter:
		switch i {
		case thinkingIndex:
			e.draft.Thinking = !e.draft.Thinking
		case applyIndex:
			a.saveSettings()
		case resetIndex:
			e.draft = defaults
			a.notice = "Defaults restored in draft. Press S to save."
		default:
			e.editing = true
			if i == promptIndex {
				a.input.set(e.draft.value(i))
			} else {
				a.input.selectValue(e.draft.value(i))
			}
		}
	case tcell.KeyRune:
		switch k.Rune() {
		case 's', 'S':
			a.saveSettings()
		case 'r', 'R':
			e.draft = defaults
			a.notice = "Defaults restored in draft. Press S to save."
		}
	}
}
func (a *app) saveSettings() {
	data, err := json.MarshalIndent(a.settings.draft, "", "  ")
	if err == nil {
		err = profile.Store(a.home, settingsFile, append(data, '\n'))
	}
	if err != nil {
		a.notice = err.Error()
		return
	}
	a.generation = a.settings.draft
	a.tuned = true
	a.settings = settingsEditor{}
	a.view = menuView
	a.notice = "Settings saved. System prompt stays in memory."
}

func (a *app) drawSettings(w, h int) {
	width := min(78, w-2)
	x := (w - width) / 2
	y := max(0, (h-20)/2)
	e := a.settings
	if h >= 21 {
		a.put(x+1, y, width-2, purple.Bold(true), "[ -o--- ]  Generation settings")
		a.put(x+1, y+1, width-2, muted, "[ ---o- ]  Applied to new replies without restarting the server.")
		y += 3
	}
	a.box(x, y, width, 13, "Generation")
	for i := 0; i <= resetIndex; i++ {
		style := text
		lead := "  "
		if i == e.index {
			style = focus
			lead = "> "
		}
		var title, val, bar string
		if i < len(controls) {
			title = controls[i].title
			val = e.draft.value(i)
			if i == 5 && val == "0" {
				val = "Server limit"
			}
			if i == 6 && val == "-1" {
				val = "Random"
			}
			if i == promptIndex && val == "" {
				val = "(empty)"
			}
			if i < 5 && width >= 58 {
				c := controls[i]
				maximum := c.hi
				if i == 2 {
					maximum = 100
				}
				pos := min(14, int(math.Round(14*(e.draft.number(i)-c.lo)/(maximum-c.lo))))
				bar = "  [" + strings.Repeat("-", pos) + "o" + strings.Repeat("-", 14-pos) + "]"
			}
		} else if i == applyIndex {
			title = "Save changes"
			val = "[S]"
		} else {
			title = "Reset defaults"
			val = "[R]"
		}
		a.put(x+2, y+i+1, width-4, style, pad(lead+pad(title, 17)+pad(val, min(width-24, 16))+bar, width-4))
		if i == promptIndex && val != "(empty)" {
			a.put(x+21, y+i+1, width-23, style, pad(val, width-23))
		}
	}
	if e.editing {
		a.inline(x+1, y+13, width-2, "Edit > ")
	} else if e.index < len(controls) {
		a.put(x+1, y+13, width-2, muted, controls[e.index].hint)
	}
	if a.notice != "" {
		a.put(x+1, h-2, width-2, amber, pad(a.notice, width-2))
	}
	hint := "Up/Down Select   < > Adjust   Enter Edit   S Save   R Reset   Esc Cancel"
	if width < 76 {
		hint = "<> Adjust  Enter Edit  S Save  Esc"
	}
	if e.editing {
		hint = "Enter Apply  Ctrl+U Clear  Esc"
	}
	a.put(x+1, h-1, width-2, purple, hint)
}
