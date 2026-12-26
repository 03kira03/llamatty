// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"llamatty/internal/profile"

	"github.com/gdamore/tcell/v2"
	"slices"
	"strconv"
	"strings"
)

type runtimeEditor struct {
	draft   runtimeSettings
	index   int
	editing bool
}

var serverLabels = []string{"API address", "Context tokens", "CPU threads", "GPU layers", "KV cache / K", "KV cache / V", "Flash attention", "Server mode", "Save changes", "Reload JSON"}
var serverHints = []string{
	"Host:port or URL. Remote servers receive messages and attachments.",
	"Tokens available to the model. Larger contexts need more memory.",
	"CPU threads used to generate a reply. 0 lets the server decide.",
	"auto, all, or a layer count. Use 0 for CPU inference.",
	"Key cache precision. Quantization can reduce memory use.",
	"Value cache precision. Quantization may need Flash Attention.",
	"Use auto unless the model or backend needs a specific value.",
	"Chat, embeddings, rerank or a multi-model router. Model must match.",
	"Save basic settings and keep advanced fields in server.json.",
	"Read server.json from disk. Unsaved changes will be discarded.",
}

func (a *app) openRuntime() {
	a.view = runtimeView
	a.runtimeEdit = runtimeEditor{draft: a.cfg.runtime}
	a.input.clear()
	a.notice = ""
	if a.state.pid != 0 {
		a.notice = "Stop the server (4) before applying changes."
	}
}
func runtimeValues(r runtimeSettings) []string {
	return []string{r.Address, strconv.Itoa(r.Context), strconv.Itoa(r.Threads), r.Layers, r.KeyCache, r.ValueCache, r.Flash, r.Mode, "[S]", "[R]"}
}
func (a *app) runtimeKey(k *tcell.EventKey) {
	e := &a.runtimeEdit
	r := &e.draft
	i := e.index
	key := k.Key()
	a.notice = ""
	if e.editing {
		switch key {
		case tcell.KeyEsc:
		case tcell.KeyEnter:
			v := strings.TrimSpace(a.input.text())
			draft := *r
			switch i {
			case 0:
				draft.Address = v
			case 1, 2:
				n, err := strconv.Atoi(v)
				if err != nil {
					a.notice = "Enter an integer."
					return
				}
				if i == 1 {
					draft.Context = n
				} else {
					draft.Threads = n
				}
			case 3:
				draft.Layers = strings.ToLower(v)
			}
			if err := draft.validate(); err != nil {
				a.notice = err.Error()
				return
			}
			*r = draft
		case tcell.KeyCtrlU:
			a.input.clear()
			return
		default:
			a.input.key(k)
			return
		}
		e.editing = false
		a.input.clear()
		return
	}
	switch key {
	case tcell.KeyEsc:
		a.view = menuView
	case tcell.KeyUp:
		a.move(-1)
	case tcell.KeyDown:
		a.move(1)
	case tcell.KeyEnter, tcell.KeyLeft, tcell.KeyRight:
		step := 1
		if key == tcell.KeyLeft {
			step = -1
		}
		cycle := func(items []string, v *string) { *v = items[(slices.Index(items, *v)+len(items)+step)%len(items)] }
		switch i {
		case 4:
			cycle(cacheTypes, &r.KeyCache)
		case 5:
			cycle(cacheTypes, &r.ValueCache)
		case 6:
			cycle(flashTypes, &r.Flash)
		case 7:
			cycle(modes, &r.Mode)
		case 8, 9:
			if key == tcell.KeyEnter {
				a.applyRuntime(i == 9)
			}
		default:
			if key == tcell.KeyEnter {
				e.editing = true
				a.input.selectValue(runtimeValues(*r)[i])
			} else if i == 1 {
				r.Context = max(1, min(16777216, r.Context+step*1024))
			} else if i == 2 {
				r.Threads = max(0, min(4096, r.Threads+step))
			} else if i == 3 {
				n, _ := strconv.Atoi(r.Layers)
				switch {
				case r.Layers == "auto" && step < 0:
					r.Layers = "all"
				case r.Layers == "auto":
					r.Layers = "0"
				case r.Layers == "all" || n == 0 && step < 0:
					r.Layers = "auto"
				default:
					r.Layers = strconv.Itoa(min(65535, n+step))
				}
			}
		}
	case tcell.KeyRune:
		switch k.Rune() {
		case 'r', 'R':
			a.applyRuntime(true)
		case 's', 'S':
			a.applyRuntime(false)
		}
	}
}

func (a *app) applyRuntime(reload bool) {
	if a.state.pid != 0 {
		a.notice = "Stop the server (4) before applying changes."
		return
	}
	r, data, err := readRuntime(a.home)
	if err == nil && !reload {
		if !bytes.Equal(data, a.savedJSON) {
			err = errors.New("File changed. Use R to reload before editing.")
		}
		r = a.runtimeEdit.draft
		if err == nil {
			err = r.validate()
		}
		if err == nil {
			data, err = json.MarshalIndent(r, "", "  ")
		}
		if err == nil {
			data = append(data, '\n')
			err = profile.Store(a.home, serverFile, data)
		}
	}
	if err != nil {
		a.notice = err.Error()
		return
	}
	a.setRuntime(r, data)
	a.view = menuView
	a.notice = "Server settings saved to " + profile.Label(a.home) + "/server.json"
	if reload {
		a.notice = "Server settings reloaded."
	}
	a.polling = false
	a.poll()
}

func (a *app) drawRuntime(w, h int) {
	width := min(78, w-2)
	x, y := (w-width)/2, max(0, (h-20)/2)
	e := a.runtimeEdit
	r := e.draft
	if h >= 20 {
		a.put(x+1, y, width-2, purple.Bold(true), "[o]----[o]  Server settings")
		a.put(x+1, y+1, width-2, muted, "Advanced JSON   "+profile.Label(a.home)+"/server.json")
		y += 3
	}
	a.box(x, y, width, 12, "Server / Engine")
	values := runtimeValues(r)
	if r.Threads == 0 {
		values[2] = "Auto"
	}
	for i, label := range serverLabels {
		prefix, style := "  ", text
		if e.index == i {
			prefix, style = "> ", focus
		}
		a.put(x+2, y+i+1, width-4, style, pad(prefix+pad(label, 18)+values[i], width-4))
	}
	hint := "Up/Down Select   < > Change   Enter Edit   S Save   R Reload   Esc Back"
	if width < 74 {
		hint = "<> Change  Enter  S Save  R  Esc"
	}
	if e.editing {
		a.inline(x+1, y+12, width-2, "Edit > ")
		hint = "Enter Apply  Ctrl+U Clear  Esc"
	} else {
		a.put(x+1, y+12, width-2, muted, serverHints[e.index])
	}
	details := fmt.Sprintf("LoRA %d   /   Functions %d   /   Max models %d", len(r.LoRA), len(r.Tools), r.MaxModels)
	if h >= 20 {
		a.put(x+1, y+13, width-2, muted, details)
	}
	notice := a.notice
	if notice == "" {
		_, local, _ := endpoint(r.Address)
		switch {
		case r.Listen != "":
			notice = "LAN listener " + r.Listen + " / API key required"
		case !local:
			notice = "External API. Only connect to a server you trust."
		case r.MCP != "":
			notice = "MCP enabled. Starting the server will run programs."
		case h < 20:
			notice = profile.Label(a.home) + "/server.json"
		}
	}
	a.put(x+1, h-2, width-2, amber, notice)
	a.put(x+1, h-1, width-2, purple, hint)
}
