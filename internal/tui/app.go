// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"llamatty/internal/attachment"
	"llamatty/internal/engine"

	"github.com/gdamore/tcell/v2"
)

type view int

const (
	menuView view = iota
	modelView
	pathView
	foldersView
	addFolderView
	chatView
	logView
	settingsView
	engineView
	runtimeView
	apiModelsView
)

var actions = []string{"chat", "models", "start", "stop", "restart", "status", "log", "settings", "engine", "quit"}
var progress = map[string]string{
	"chat": "Opening chat", "models": "Finding models", "start": "Starting server",
	"stop": "Stopping server", "restart": "Restarting server", "status": "Checking status",
	"log": "Opening log", "quit": "Closing", "back": "Returning to menu",
	"config": "Opening server settings", "settings": "Opening settings", "engine": "Checking engine",
}

type job struct {
	key     string
	config  config
	backend *server
}
type result struct {
	key     string
	backend *server
	health  health
	err     error
}
type token struct {
	text  string
	done  bool
	speed float64
	used  int
	err   error
}
type app struct {
	s                                 tcell.Screen
	cfg                               config
	server                            *server
	state                             health
	view                              view
	menuIndex, modelIndex, slashIndex int
	files                             []engine.Model
	library                           libraryUI
	check                             modelCheck
	input                             editor
	notice                            string
	busy                              string
	frame                             int
	polling, exiting, paste           bool
	jobs                              chan job
	results                           chan result
	ctx                               context.Context
	workers                           sync.WaitGroup

	messages       []message
	media          map[int][]attachment.Media
	pendingMedia   []attachment.Media
	mediaBytes     int
	attachment     string
	attached       int
	stream         chan token
	cancel         context.CancelFunc
	scroll         int // lines above the live bottom
	distance, page int
	home           string
	engine         engineUI
	generation     generation
	tuned          bool
	settings       settingsEditor
	runtimeEdit    runtimeEditor
	savedJSON      []byte
	apiModel       string
	apiIDs         []string
	pendingStart   string
}

func newApp(s tcell.Screen, c config) *app {
	a := &app{s: s, cfg: c, server: newServer(c.port), jobs: make(chan job, 2), results: make(chan result, 2)}
	a.home, _ = os.UserHomeDir()
	a.library.load(a.home)
	a.initRuntime()
	a.initLocal()
	return a
}

func (a *app) worker() {
	defer a.workers.Done()
	var active *server
	defer func() {
		if active != nil {
			active.stop()
		}
	}()
	for {
		select {
		case <-a.ctx.Done():
			return
		case j := <-a.jobs:
			begin := time.Now()
			active = j.backend
			h, err := active.action(a.ctx, j.config, j.key)
			if j.key != "poll" {
				select {
				case <-a.ctx.Done():
					return
				case <-time.After(500*time.Millisecond - time.Since(begin)):
				}
			}
			select {
			case a.results <- result{j.key, j.backend, h, err}:
			case <-a.ctx.Done():
				return
			}
		}
	}
}

func (a *app) loop(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	a.ctx = ctx
	a.scan()
	a.workers.Add(1)
	go a.worker()
	defer func() { cancel(); a.workers.Wait() }()
	events := make(chan tcell.Event, 32)
	exit := make(chan struct{})
	go a.s.ChannelEvents(events, exit)
	defer close(exit)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	a.poll()
	dirty := true
	for !a.exiting {
		if dirty {
			a.draw()
			dirty = false
		}
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-events:
			if !ok {
				return nil
			}
			switch ev := e.(type) {
			case *tcell.EventKey:
				a.key(ev)
			case *tcell.EventResize:
				a.s.Sync()
			case *tcell.EventMouse:
				if ev.Buttons()&tcell.WheelUp != 0 {
					a.move(-3)
				}
				if ev.Buttons()&tcell.WheelDown != 0 {
					a.move(3)
				}
			case *tcell.EventPaste:
				a.paste = ev.Start()
			case *tcell.EventError:
				return ev
			}
			dirty = !a.paste
		case catalog := <-a.library.scan:
			a.scanned(catalog)
			dirty = true
		case res := <-a.results:
			a.finish(res)
			dirty = true
		case update := <-a.engine.events:
			a.installed(update)
			dirty = true
		case t, open := <-a.stream:
			if !open {
				t = token{done: true, err: context.Canceled}
			}
			a.receive(t)
			dirty = true
		case <-tick.C:
			a.frame++
			if a.frame%40 == 0 || (a.loading() && a.frame%8 == 0) {
				a.poll()
			}
			dirty = a.library.scan != nil || a.busy != "" || a.loading() || a.cancel != nil || a.engine.installing != nil || (a.view == logView && a.frame%10 == 0)
		}
	}
	return nil
}

func (a *app) loading() bool { return !a.state.ready && (a.state.pid > 0 || a.state.code == 503) }

func (a *app) poll() {
	if a.busy == "" && !a.polling && a.view != chatView {
		a.polling = true
		a.jobs <- job{"poll", a.cfg, a.server}
	}
}

func (a *app) begin(key string) {
	if a.busy != "" {
		return
	}
	a.input.clear()
	if (key == "start" || key == "restart") && (a.server.remote || a.state.external) {
		a.notice = "External API. Start it on the server host."
		return
	}
	if (key == "start" || key == "restart") && a.cfg.server == "" && !a.state.external {
		a.openEngine()
		return
	}
	if (key == "start" || key == "restart") && a.library.scan != nil && !a.server.router {
		a.notice = "Waiting for model discovery. Retry when it finishes."
		return
	}
	if (key == "start" || key == "restart") && (a.cfg.runtime.MCP != "" || a.cfg.runtime.Listen != "") && a.pendingStart == "" {
		a.pendingStart = key
		a.notice = "Run configured MCP programs? Y confirm / N cancel"
		if a.cfg.runtime.Listen != "" {
			a.notice = "Expose API on LAN? Y confirm / N cancel"
			if a.cfg.runtime.MCP != "" {
				a.notice = "Expose API on LAN and run MCP programs? Y confirm / N cancel"
			}
		}
		return
	}
	a.busy = key
	a.notice = ""
	a.jobs <- job{key, a.cfg, a.server}
}

func (a *app) finish(r result) {
	if r.backend != nil && r.backend != a.server {
		return
	}
	before := a.state
	a.state = r.health
	if r.key == "poll" {
		a.polling = false
		if a.engine.first {
			a.engine.first = false
			if a.view == menuView && a.busy == "" && !a.server.remote && !a.state.ready && a.state.code != 503 && a.cfg.server == "" && len(a.input.value) == 0 {
				a.openEngine()
			}
		}
		if before.pid > 0 && a.state.pid == 0 && a.busy == "" {
			a.notice = "Server exited. Open the log (7) for details."
		}
		return
	}
	a.busy = ""
	if r.err != nil {
		a.notice = r.err.Error()
		return
	}
	switch r.key {
	case "config":
		a.openRuntime()
	case "settings":
		a.openSettings()
	case "engine":
		a.openEngine()
	case "chat":
		if a.state.ready {
			a.view = chatView
			a.scroll = 0
		} else {
			a.notice = "Wait for Ready, or start the server (3)."
		}
	case "models":
		if (a.state.external || a.server.router) && a.state.ready && len(a.state.models) > 0 {
			a.apiIDs = a.state.models
			a.modelIndex = 0
			for i, id := range a.apiIDs {
				if id == a.apiModel {
					a.modelIndex = i
				}
			}
			a.view = apiModelsView
			return
		}
		if a.state.pid != 0 || a.state.external {
			a.notice = "Stop the server before switching models."
			return
		}
		a.view = modelView
		a.scan()
	case "log":
		a.view = logView
		a.scroll = 0
	case "quit":
		a.exiting = true
	case "back":
		a.view = menuView
	case "stop":
		a.notice = "Server stopped."
	case "start", "restart":
		if a.state.pid == 0 {
			a.notice = "Server exited. Check the log (7)."
		}
	case "status":
		a.notice = "Status refreshed."
	}
}

func (a *app) move(delta int) {
	switch a.view {
	case runtimeView:
		if !a.runtimeEdit.editing {
			a.runtimeEdit.index = (a.runtimeEdit.index + delta + len(serverLabels)) % len(serverLabels)
		}
	case apiModelsView:
		if n := len(a.apiIDs); n > 0 {
			a.modelIndex = (a.modelIndex + delta%n + n) % n
		}
	case settingsView:
		if !a.settings.editing {
			a.settings.index = (a.settings.index + delta + resetIndex + 1) % (resetIndex + 1)
		}
	case engineView:
		if !a.engine.editing && !a.engine.confirm && a.engine.installing == nil {
			a.engine.index = (a.engine.index + delta + 5) % 5
		}
	case menuView:
		a.menuIndex = (a.menuIndex + delta + len(actions)) % len(actions)
		a.input.clear()
	case foldersView:
		if !a.library.removing {
			a.library.index = max(0, min(len(a.roots()), a.library.index+delta))
		}
	case modelView:
		n := len(a.files) + 1
		a.modelIndex = max(0, min(n-1, a.modelIndex+delta))
	case chatView, logView:
		a.scroll = max(0, min(a.distance, a.scroll-delta))
	}
}

func (a *app) key(k *tcell.EventKey) {
	key := k.Key()
	if a.paste {
		if (a.view == runtimeView && a.runtimeEdit.editing) || a.view == chatView || a.view == pathView || a.view == addFolderView || (a.view == engineView && a.engine.editing) || (a.view == settingsView && a.settings.editing) {
			switch key {
			case tcell.KeyEnter, tcell.KeyCtrlJ:
				if a.view == chatView {
					a.input.insert('\n')
				} else if a.view == settingsView && a.settings.index == promptIndex {
					a.input.insert(' ')
				}
			case tcell.KeyTab:
				a.input.insert('\t')
			case tcell.KeyRune:
				a.input.insert(k.Rune())
			}
		}
		return
	}
	if a.pendingStart != "" {
		if key == tcell.KeyRune && (k.Rune() == 'y' || k.Rune() == 'Y') {
			a.begin(a.pendingStart)
		} else {
			a.notice = "Cancelled."
		}
		a.pendingStart = ""
		return
	}
	if a.view == engineView && a.engine.installing != nil {
		a.engineKey(k)
		return
	}
	if key == tcell.KeyCtrlC {
		if a.cancel != nil {
			a.cancel()
		} else if a.view == menuView {
			a.exiting = true
		} else {
			a.back()
		}
		return
	}
	if a.busy != "" {
		return
	}
	if key == tcell.KeyCtrlD {
		if a.view == menuView {
			a.begin("quit")
		} else {
			a.back()
		}
		return
	}
	if a.view == chatView {
		a.chatKey(k)
		return
	}
	if a.view == runtimeView {
		a.runtimeKey(k)
		return
	}
	if a.view == settingsView {
		a.settingsKey(k)
		return
	}
	if a.view == engineView {
		a.engineKey(k)
		return
	}
	if a.view == foldersView || a.view == addFolderView {
		a.folderKey(k)
		return
	}
	if a.view == modelView && a.library.scan != nil && key != tcell.KeyEsc {
		return
	}
	if a.view == pathView {
		if key == tcell.KeyEsc {
			a.input.clear()
			a.view = modelView
			a.notice = ""
			return
		}
		if key == tcell.KeyEnter {
			p, err := engine.ModelPath(a.input.text())
			if err != nil {
				a.notice = err.Error()
				return
			}
			a.input.clear()
			a.view = modelView
			a.check = modelCheck{}
			a.notice = ""
			if idx := a.fileIndex(p); idx >= 0 {
				a.modelIndex = idx
				return
			}
			a.files = append(a.files, engine.Model{Path: p, Name: filepath.Base(p), Source: "File"})
			a.modelIndex = len(a.files) - 1
			return
		}
		a.input.key(k)
		return
	}
	switch key {
	case tcell.KeyEsc:
		if a.view == menuView {
			a.input.clear()
		} else {
			a.back()
		}
		return
	case tcell.KeyUp, tcell.KeyDown:
		delta := 1
		if key == tcell.KeyUp {
			delta = -1
		}
		if a.view == modelView {
			n := len(a.files) + 1
			a.modelIndex = (a.modelIndex + delta + n) % n
		} else {
			a.move(delta)
		}
		return
	}
	if a.view == logView {
		if key == tcell.KeyEnter || k.Rune() == 'q' || k.Rune() == '0' {
			a.back()
		} else {
			a.pageKey(key)
		}
		return
	}
	if a.view == apiModelsView {
		if key == tcell.KeyEnter {
			a.apiModel = a.apiIDs[a.modelIndex]
			a.back()
		}
		return
	}
	if a.view == modelView {
		switch key {
		case tcell.KeyEnter:
			if a.modelIndex < len(a.files) {
				file := a.files[a.modelIndex]
				if a.inspect(file.Path).err != nil {
					return
				}
				if a.server.router && !strings.EqualFold(filepath.Ext(file.Path), ".gguf") {
					a.notice = "Router needs a .gguf folder. Use chat mode for Ollama blobs."
					return
				}
				a.cfg.model = file.Path
				a.cfg.modelChosen = true
				a.library.selected = file
				a.back()
			} else {
				a.view = pathView
				a.notice = ""
			}
		case tcell.KeyPgUp:
			a.move(-a.page)
		case tcell.KeyPgDn:
			a.move(a.page)
		case tcell.KeyHome:
			a.modelIndex = 0
		case tcell.KeyEnd:
			a.modelIndex = len(a.files)
		case tcell.KeyRune:
			switch k.Rune() {
			case 'r', 'R':
				a.notice = ""
				a.scan()
			case 'f', 'F':
				a.openFolders()
			case 'o', 'O':
				a.view = pathView
				a.notice = ""
			}
		}
		return
	}
	if key == tcell.KeyEnter {
		cmd := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(a.input.text())), "/")
		if cmd == "c" || cmd == "config" {
			a.begin("config")
			return
		}
		if cmd == "" {
			a.begin(actions[a.menuIndex])
			return
		}
		for i, act := range actions {
			if cmd == act || cmd == strconv.Itoa((i+1)%len(actions)) || (act == "quit" && (cmd == "exit" || cmd == "q")) {
				a.menuIndex = i
				a.begin(act)
				return
			}
		}
		a.notice = "Unknown command. Choose 0-9 or type status."
		a.input.clear()
	} else if len(a.input.value) < 32 || key != tcell.KeyRune {
		a.input.key(k)
	}
}

func (a *app) pageKey(k tcell.Key) {
	switch k {
	case tcell.KeyPgUp:
		a.move(-a.page)
	case tcell.KeyPgDn:
		a.move(a.page)
	case tcell.KeyHome:
		a.scroll = a.distance
	case tcell.KeyEnd:
		a.scroll = 0
	}
}

func (a *app) back() {
	if a.library.changed {
		a.library.changed = false
		a.scan()
	}
	if a.cancel != nil {
		a.cancel()
	}
	a.stream = nil
	a.cancel = nil
	a.messages = nil
	a.media = nil
	a.pendingMedia = nil
	a.mediaBytes = 0
	a.attachment = ""
	a.attached = 0
	a.view = menuView
	a.scroll = 0
	a.begin("back")
}

func (a *app) modelName() string {
	if a.server.remote || a.state.external || a.server.router {
		if a.apiModel != "" {
			return a.apiModel
		}
		if len(a.state.models) > 0 {
			return a.state.models[0]
		}
		if a.server.router {
			return "Router / " + homeLabel(a.cfg.routerDir(), a.home)
		}
		if a.server.remote {
			return "Remote API"
		}
	}
	if a.state.external {
		if a.state.model != "" {
			return a.state.model
		}
		return "External server"
	}
	if a.cfg.model == "" {
		if a.library.scan != nil {
			return "Finding models..."
		}
		return "No GGUF selected / Choose model (2)"
	}
	if a.library.selected.Path == a.cfg.model {
		return a.library.selected.Name
	}
	return filepath.Base(a.cfg.model)
}

func (a *app) stateText() (string, string) {
	if a.busy != "" {
		return progress[a.busy], ""
	}
	server, api := "Stopped", "Offline"
	if a.state.pid != 0 {
		server = fmt.Sprintf("Running / PID %d", a.state.pid)
	}
	if a.state.external {
		server = "External / unmanaged"
	}
	if a.state.ready {
		api = "Ready / HTTP 200"
	} else if a.loading() {
		api = "Loading model..."
	} else if a.state.code != 0 {
		api = fmt.Sprintf("Unavailable / HTTP %d", a.state.code)
	}
	return server, api
}
