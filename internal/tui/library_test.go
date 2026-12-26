// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"llamatty/internal/profile"
	"llamatty/internal/testgguf"
)

func writeManifest(t *testing.T, root, name, digest string) {
	t.Helper()
	dir := filepath.Join(root, "manifests", "registry.ollama.ai", "library", name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:%s"}]}`, digest)
	if err := os.WriteFile(filepath.Join(dir, "latest"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestOllamaChoice(t *testing.T) {
	a, s := testApp(t)
	root := os.Getenv("OLLAMA_MODELS")
	digest := strings.Repeat("a", 64)
	writeManifest(t, root, "sample", digest)
	path := filepath.Join(root, "blobs", "sha256-"+digest)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, testgguf.File("qwen3", 0, 1), 0600); err != nil {
		t.Fatal(err)
	}
	a.finish(result{key: "models"})
	waitForScan(t, a)
	a.draw()
	frame := snapshot(s)
	for _, label := range []string{"[F] Folders", "Ollama", "sample:latest", "File checks passed"} {
		if !strings.Contains(frame, label) {
			t.Fatal(label, frame)
		}
	}
	press(a, tcell.KeyEnter)
	if a.modelName() != "sample:latest" || a.cfg.model != path {
		t.Fatal(a.modelName(), a.cfg.model)
	}
	args, err := a.cfg.serverArgs("127.0.0.1")
	if err != nil || args[0] != "--model" || args[1] != path {
		t.Fatal(args, err)
	}
	if err := os.WriteFile(path, []byte("not GGUF"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.cfg.serverArgs("127.0.0.1"); err == nil {
		t.Fatal("changed blob accepted")
	}
}

func TestFolderManager(t *testing.T) {
	a, s := testApp(t)
	first, second := t.TempDir(), t.TempDir()
	model := filepath.Join(second, "nested space", "test.gguf")
	if err := os.MkdirAll(filepath.Dir(model), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(model, testgguf.File("llama", 0, 1), 0600); err != nil {
		t.Fatal(err)
	}
	a.finish(result{key: "models"})
	waitForScan(t, a)
	typeText(a, "f")
	if a.view != foldersView {
		t.Fatal(a.view)
	}
	for _, dir := range []string{first, second} {
		typeText(a, "a")
		a.paste = true
		typeText(a, dir)
		a.paste = false
		press(a, tcell.KeyEnter)
		if a.view != foldersView {
			t.Fatal(a.notice)
		}
	}
	typeText(a, "a"+second)
	press(a, tcell.KeyEnter)
	if a.view != addFolderView || !strings.Contains(a.notice, "already") {
		t.Fatal(a.notice)
	}
	press(a, tcell.KeyEsc)
	press(a, tcell.KeyEsc)
	waitForScan(t, a)
	a.draw()
	if a.cfg.model != model || !strings.Contains(snapshot(s), "test.gguf") {
		t.Fatal(snapshot(s))
	}
	var restored libraryUI
	restored.load(a.home)
	if restored.readErr != nil || !slices.Equal(restored.saved, []string{first, second}) {
		t.Fatal(restored)
	}
	typeText(a, "f")
	press(a, tcell.KeyDown)
	typeText(a, "dn")
	if len(a.library.saved) != 2 {
		t.Fatal("cancel failed")
	}
	typeText(a, "d")
	a.move(3) // mouse wheel cannot change the confirmed target
	typeText(a, "y")
	press(a, tcell.KeyEsc)
	waitForScan(t, a)
	if len(a.files) != 0 || a.cfg.model != "" {
		t.Fatal(a.files, a.cfg.model)
	}
	if _, err := os.Stat(model); err != nil {
		t.Fatal("unlink changed file", err)
	}
	restored.load(a.home)
	if !slices.Equal(restored.saved, []string{first}) {
		t.Fatal(restored.saved)
	}
}

func TestFoldersCLI(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	t.Setenv("LLAMATTY_MODELS", first+string(os.PathListSeparator)+second)
	for _, args := range [][]string{nil, {"--models-dir", first, "--models-dir", second}} {
		c, err := parse(args, io.Discard, "")
		if err != nil || first != c.modelsDir || !slices.Equal(c.extraDirs, []string{second}) {
			t.Fatal(c, err)
		}
	}
	c, err := parse([]string{"--models-dir", second}, io.Discard, "")
	if err != nil || c.modelsDir != second || len(c.extraDirs) != 0 {
		t.Fatal(c, err)
	}
}

func TestSplitSnapshotSelection(t *testing.T) {
	a, _ := testApp(t)
	hub := filepath.Join(os.Getenv("HF_HUB_CACHE"), "models--org--name", "snapshots")
	old := filepath.Join(hub, "aa", "model-00001-of-00002.gguf")
	good := filepath.Join(hub, "bb", filepath.Base(old))
	for _, path := range []string{old, good} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(old, testgguf.File("llama", 0, 2), 0600); err != nil {
		t.Fatal(err)
	}
	// The first shard is shared. Only the second snapshot is complete.
	if err := os.Symlink(old, good); err != nil {
		if err := os.Link(old, good); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(hub, "bb", "model-00002-of-00002.gguf"), testgguf.File("llama", 1, 2), 0600); err != nil {
		t.Fatal(err)
	}
	a.finish(result{key: "models"})
	waitForScan(t, a)
	if len(a.files) != 2 || a.files[1].Path != good {
		t.Errorf("complete snapshot hidden: %v", a.files)
	}
	// Also exercise opening a file outside the indexed roots.
	a.files = a.files[:min(1, len(a.files))]
	typeText(a, "o"+good)
	press(a, tcell.KeyEnter)
	press(a, tcell.KeyEnter)
	if a.cfg.model != good || a.view != menuView {
		t.Fatalf("opening %s selected %s: %v", good, a.cfg.model, a.check.err)
	}
}

func TestRouterSelection(t *testing.T) {
	for _, via := range []string{"folder", "open"} {
		t.Run(via, func(t *testing.T) {
			a, _ := testApp(t)
			r := defaultRuntime()
			r.Mode = "router"
			a.setRuntime(r, nil)
			extra := t.TempDir()
			if via == "folder" {
				a.library.saved = []string{extra}
			} else {
				a.cfg.modelsDir = filepath.Join(t.TempDir(), "missing")
			}
			primary := a.cfg.modelsDir
			model := filepath.Join(extra, "test.gguf")
			if err := os.WriteFile(model, testgguf.File("llama", 0, 1), 0600); err != nil {
				t.Fatal(err)
			}
			a.finish(result{key: "models"})
			waitForScan(t, a)
			if via == "open" {
				typeText(a, "o"+model)
				press(a, tcell.KeyEnter)
			}
			press(a, tcell.KeyEnter)
			args, err := a.cfg.serverArgs("127.0.0.1")
			if err != nil || len(args) < 2 || args[0] != "--models-dir" || args[1] != extra {
				t.Fatalf("expected router folder %s, got %v, %v", extra, args, err)
			}
			if a.cfg.modelsDir != primary || a.cfg.model != model {
				t.Fatal("selection changed discovery roots or lost the model")
			}
		})
	}
}

func TestFolderEditsAcrossSessions(t *testing.T) {
	a, _ := testApp(t)
	b, _ := testApp(t)
	b.home = a.home
	a.openFolders()
	b.openFolders()
	first, second, third := t.TempDir(), t.TempDir(), t.TempDir()
	add := func(session *app, path string) {
		t.Helper()
		typeText(session, "a"+path)
		press(session, tcell.KeyEnter)
		if session.view != foldersView {
			t.Fatal(session.notice)
		}
	}
	check := func(want ...string) {
		t.Helper()
		var current libraryUI
		current.load(a.home)
		if current.readErr != nil || !slices.Equal(current.saved, want) {
			t.Fatalf("expected %v, got %v (%v)", want, current.saved, current.readErr)
		}
	}
	add(a, first)
	add(b, second)
	check(first, second)
	typeText(a, "dy")
	check(second)
	add(b, third)
	check(second, third)
}

func TestExternalAPIToLocalLibrary(t *testing.T) {
	a, screen := testApp(t)
	local := filepath.Join(a.cfg.modelsDir, "local.gguf")
	if err := os.WriteFile(local, testgguf.File("llama", 0, 1), 0600); err != nil {
		t.Fatal(err)
	}
	a.finish(result{key: "models", health: health{external: true, ready: true, models: []string{"external-id"}}})
	a.draw()
	if a.view != apiModelsView || !strings.Contains(snapshot(screen), "change port") {
		t.Fatal(snapshot(screen))
	}
	press(a, tcell.KeyEsc)
	a.finish(result{key: "back"})
	a.finish(result{key: "models"})
	waitForScan(t, a)
	if a.view != modelView || len(a.files) != 1 || a.files[0].Path != local {
		t.Fatal(a.view, a.files)
	}
}

func TestFolderEditPreservesInvalidFile(t *testing.T) {
	a, _ := testApp(t)
	a.openFolders()
	if err := profile.Store(a.home, foldersFile, []byte("[")); err != nil {
		t.Fatal(err)
	}
	typeText(a, "a"+t.TempDir())
	press(a, tcell.KeyEnter)
	data, err := os.ReadFile(filepath.Join(profile.Dir(a.home), foldersFile))
	if err != nil || string(data) != "[" || a.view != addFolderView || !strings.Contains(a.notice, "folders.json") {
		t.Fatal(string(data), err, a.notice)
	}
}
