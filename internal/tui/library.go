// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"llamatty/internal/engine"
	"llamatty/internal/profile"

	"github.com/gdamore/tcell/v2"
)

const foldersFile = "folders.json"

type libraryUI struct {
	saved             []string
	selected          engine.Model
	scan              <-chan engine.Catalog
	cancel            context.CancelFunc
	warning           string
	index             int
	removing, changed bool
	readErr           error
}

func (l *libraryUI) load(home string) {
	l.saved, l.readErr = nil, nil
	if home == "" {
		return
	}
	raw, err := os.ReadFile(filepath.Join(profile.Dir(home), foldersFile))
	if os.IsNotExist(err) {
		return
	}
	var paths []string
	if err == nil {
		err = json.Unmarshal(raw, &paths)
	}
	for _, dir := range paths {
		if !filepath.IsAbs(dir) {
			err = errors.New("expected absolute folder paths")
			break
		}
	}
	if err != nil {
		l.readErr = err
		return
	}
	l.saved = paths
}

func (a *app) roots() []engine.ModelRoot {
	roots := []engine.ModelRoot{{Source: "Local", Path: a.cfg.modelsDir}}
	for _, path := range a.cfg.extraDirs {
		roots = append(roots, engine.ModelRoot{Source: "CLI", Path: path})
	}
	for _, path := range a.library.saved {
		roots = append(roots, engine.ModelRoot{Source: "Folder", Path: path})
	}
	return append(roots, engine.AutoRoots(a.home)...)
}

func (a *app) scan() {
	l := &a.library
	if l.cancel != nil {
		l.cancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	result := make(chan engine.Catalog, 1)
	l.scan, l.cancel = result, cancel
	roots := a.roots()
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		result <- engine.Discover(ctx, roots)
	}()
}

func (a *app) fileIndex(path string) int {
	if path == "" {
		return -1
	}
	idx := slices.IndexFunc(a.files, func(m engine.Model) bool { return m.Path == path })
	if idx >= 0 {
		return idx
	}
	// An explicitly opened path may be another link to an indexed model.
	st, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return slices.IndexFunc(a.files, func(m engine.Model) bool {
		other, err := os.Stat(m.Path)
		return err == nil && engine.SameModel(path, m.Path, st, other)
	})
}

func (a *app) scanned(c engine.Catalog) {
	l := &a.library
	l.cancel()
	l.scan, l.cancel = nil, nil
	l.warning = c.Warning
	if l.readErr != nil {
		l.warning = "Check folders.json: " + l.readErr.Error()
	}
	a.files = c.Models
	a.check = modelCheck{}
	idx := a.fileIndex(a.cfg.model)
	if idx < 0 && a.cfg.model != "" && (l.selected.Source == "File" || l.selected.Path == "") {
		// Explicit --model and O selections can be outside the search roots.
		if path, err := engine.ModelPath(a.cfg.model); err == nil {
			a.files = append([]engine.Model{{Path: path, Name: filepath.Base(path), Source: "File"}}, a.files...)
			idx = 0
		}
	}
	if idx < 0 {
		a.cfg.modelChosen = false
		idx = 0
	}
	if a.view != apiModelsView {
		a.modelIndex = idx
	}
	l.selected = engine.Model{}
	if len(a.files) > 0 {
		l.selected = a.files[idx]
	}
	a.cfg.model = l.selected.Path
}

func (a *app) openFolders() {
	a.view = foldersView
	a.library.index = 1 + len(a.cfg.extraDirs)
	if len(a.library.saved) == 0 {
		a.library.index = len(a.roots())
	}
	a.library.removing = false
	a.notice = ""
}

// Apply just the requested edit to the current file, not a stale UI snapshot.
func (a *app) editFolder(path string, add bool) bool {
	lock, err := profile.Lock(a.home, foldersFile)
	if err != nil {
		a.notice = err.Error()
		return false
	}
	defer lock.Close()
	l := &a.library
	var current libraryUI
	current.load(a.home)
	if current.readErr != nil {
		a.notice = "Fix folders.json before editing"
		return false
	}
	l.readErr = nil
	if !slices.Equal(l.saved, current.saved) {
		l.saved = current.saved
		l.index = min(l.index, len(a.roots()))
		l.changed = true
	}
	paths := slices.Clone(l.saved)
	if add {
		st, err := os.Stat(path)
		if err != nil {
			a.notice = err.Error()
			return false
		}
		if !st.IsDir() {
			a.notice = "Choose a folder, not a file."
			return false
		}
		for _, root := range a.roots() {
			info, e := os.Stat(root.Path)
			if path == root.Path || (e == nil && os.SameFile(info, st)) {
				a.notice = "Folder already included."
				return false
			}
		}
		paths = append(paths, path)
	} else {
		idx := slices.Index(paths, path)
		if idx < 0 {
			a.notice = "Folder already unlinked."
			return false
		}
		paths = slices.Delete(paths, idx, idx+1)
	}
	data, err := json.MarshalIndent(paths, "", "  ")
	if err == nil {
		err = profile.Store(a.home, foldersFile, append(data, '\n'))
	}
	if err != nil {
		a.notice = err.Error()
		return false
	}
	l.saved = paths
	l.changed = true
	return true
}

func (a *app) addFolder() {
	path, err := engine.LocalPath(a.input.text())
	if err != nil {
		a.notice = err.Error()
		return
	}
	if a.editFolder(path, true) {
		a.input.clear()
		a.view = foldersView
		a.library.index = len(a.cfg.extraDirs) + len(a.library.saved)
		a.notice = "Saved. Esc to refresh models."
	}
}

func (a *app) folderKey(k *tcell.EventKey) {
	l := &a.library
	a.notice = ""
	if a.view == addFolderView {
		switch k.Key() {
		case tcell.KeyEsc:
			a.input.clear()
			a.view = foldersView
		case tcell.KeyEnter:
			a.addFolder()
		default:
			a.input.key(k)
		}
		return
	}
	saved := l.index - 1 - len(a.cfg.extraDirs)
	if l.removing {
		l.removing = false
		if k.Rune() == 'y' || k.Rune() == 'Y' {
			if a.editFolder(l.saved[saved], false) {
				l.index = max(0, l.index-1)
				a.notice = "Folder unlinked. Files unchanged."
			}
		}
		return
	}
	switch k.Key() {
	case tcell.KeyEsc:
		a.view = modelView
		if l.changed {
			l.changed = false
			a.scan()
		}
	case tcell.KeyUp:
		a.move(-1)
	case tcell.KeyDown:
		a.move(1)
	case tcell.KeyEnter:
		if l.index == len(a.roots()) {
			a.view = addFolderView
		} else {
			a.notice = "A to add another folder."
		}
	case tcell.KeyRune:
		switch k.Rune() {
		case 'a', 'A', '+':
			a.view = addFolderView
		case 'd', 'D', '-':
			if saved >= 0 && saved < len(l.saved) {
				l.removing = true
			} else {
				a.notice = "Only added folders can be unlinked."
			}
		}
	}
}

func homeLabel(path, home string) string {
	if home != "" {
		if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return path
}

func (a *app) drawFolders(w, h int) {
	l := &a.library
	a.put(2, 0, w-4, purple.Bold(true), "Models  /  Folders")
	if a.view == addFolderView {
		a.put(2, 2, w-4, text, "Path to a model folder")
		a.inline(2, 4, w-4, "> ")
		a.put(2, 6, w-4, muted, "Includes subfolders. No copies.")
		a.put(2, h-1, w-4, purple, "Enter Save   Esc Cancel")
	} else {
		a.put(2, 1, w-4, muted, "Automatic sources and saved folders")
		roots := a.roots()
		first := max(0, l.index-(h-9))
		for i := first; i <= len(roots) && i < first+h-8; i++ {
			label := "+  Add folder"
			if i < len(roots) {
				root := roots[i]
				label = fmt.Sprintf("%-13s %s", root.Source, homeLabel(root.Path, a.home))
			}
			st, lead := text, "  "
			if i == l.index {
				st, lead = focus, "> "
			}
			a.put(2, 3+i-first, w-4, st, pad(lead+label, w-4))
		}
		if l.index < len(roots) {
			for i, line := range wrap(roots[l.index].Path, w-4) {
				if i >= 3 {
					break
				}
				a.put(2, h-5+i, w-4, muted, line)
			}
		}
		a.put(2, h-1, w-4, purple, "A Add   D Unlink   Esc Models")
	}
	notice := a.notice
	if l.removing {
		notice = "Unlink only? Y Yes / N Cancel"
	}
	if l.readErr != nil {
		notice = "Check folders.json: " + l.readErr.Error()
	}
	a.put(2, h-2, w-4, amber, notice)
}

func (a *app) picker(w, h int) {
	title := "Models  /  GGUF"
	if a.view == pathView {
		a.put(2, 0, w-4, purple.Bold(true), title)
		a.put(2, 4, w-4, text, "Enter the path to a GGUF file")
		a.inline(2, 6, w-4, "> ")
		a.put(2, h-1, w-4, purple, "Enter  Inspect    Esc  Cancel")
	} else {
		a.put(2, 0, w-4, purple.Bold(true), fmt.Sprintf("%s  /  %d", title, len(a.files)))
		a.put(w-13, 0, 11, mint, "[F] Folders")
		if a.library.scan != nil {
			a.put(2, 3, w-4, text, "Searching model folders...")
			a.put(2, 5, w-4, purple, loadingBar(a.frame, min(w-4, 32)))
			a.put(2, h-1, w-4, purple, "Esc Menu")
			return
		}
		a.page = h - 6
		if len(a.files) > 0 {
			a.page -= 9
			if a.modelIndex < len(a.files) {
				m := a.files[a.modelIndex]
				a.put(2, 1, w-4, muted, homeLabel(filepath.Dir(m.Path), a.home))
				a.compatibility(w, h, a.inspect(m.Path))
			}
		}
		first := max(0, a.modelIndex-a.page+1)
		for i := first; i <= len(a.files) && i < first+a.page; i++ {
			name := "+  Open a GGUF file by path"
			if i < len(a.files) {
				m := a.files[i]
				if w >= 58 {
					name = fmt.Sprintf("%-13s %s", m.Source, m.Name)
				} else {
					name = m.Name
				}
			}
			style, lead := text, "  "
			if i == a.modelIndex {
				style, lead = focus, "> "
			}
			a.put(2, 3+i-first, w-4, style, pad(lead+name, w-4))
		}
		if len(a.files) == 0 {
			a.put(2, 6, w-4, muted, "No GGUF models found.")
			a.put(2, 7, w-4, muted, "F Folders  /  O Open file")
		}
		hint := "Up/Down  Enter Select  F Folders  R Scan  O Open  Esc Back"
		if w < 64 {
			hint = "Enter Select  R Scan  O Open  Esc"
		}
		a.put(2, h-1, w-4, purple, hint)
	}
	notice := a.notice
	if notice == "" && a.view == modelView {
		notice = a.library.warning
	}
	a.put(2, h-2, w-4, amber, strings.TrimSpace(notice))
}
