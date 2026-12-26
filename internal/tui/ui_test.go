// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"context"
	"flag"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"llamatty/internal/attachment"
	"llamatty/internal/engine"
	"llamatty/internal/testgguf"

	"github.com/gdamore/tcell/v2"
)

func TestLicenseFlag(t *testing.T) {
	var out strings.Builder
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if _, err := parse([]string{"--license"}, &out, read("docs/NOTICE")+"\n"+read("LICENSE")); err != flag.ErrHelp {
		t.Fatalf("expected to exit before TUI initialization, got %v", err)
	}
	for _, s := range []string{"AGPL-3.0-only", "The ggml authors", "GNU AFFERO GENERAL PUBLIC LICENSE", "END OF TERMS AND CONDITIONS"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("missing %q in --license output", s)
		}
	}
}

func testApp(t *testing.T) (*app, tcell.SimulationScreen) {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(80, 24)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("OLLAMA_MODELS", t.TempDir())
	t.Setenv("HF_HUB_CACHE", t.TempDir())
	a := newApp(s, config{modelsDir: t.TempDir(), contextSize: 8192, port: 8080})
	a.ctx = t.Context()
	return a, s
}

func waitForScan(t *testing.T, a *app) {
	t.Helper()
	select {
	case c := <-a.library.scan:
		a.scanned(c)
	case <-time.After(5 * time.Second):
		t.Fatal("model scan timeout")
	}
}

func snapshot(s tcell.SimulationScreen) string {
	cells, w, _ := s.GetContents()
	var out strings.Builder
	for i, c := range cells {
		if len(c.Runes) > 0 {
			out.WriteString(string(c.Runes))
		} else {
			out.WriteRune(' ')
		}
		if (i+1)%w == 0 {
			out.WriteRune('\n')
		}
	}
	return out.String()
}

func press(a *app, key tcell.Key) { a.key(tcell.NewEventKey(key, 0, tcell.ModNone)) }
func typeText(a *app, s string) {
	for _, c := range s {
		a.key(tcell.NewEventKey(tcell.KeyRune, c, tcell.ModNone))
	}
}

func TestMenu(t *testing.T) {
	a, s := testApp(t)
	a.draw()
	frame := snapshot(s)
	t.Log("\n" + frame)
	for _, str := range []string{"No GGUF", "Start API server", "Stopped", "Log", "8192", "127.0.0.1"} {
		if !strings.Contains(strings.ToLower(frame), strings.ToLower(str)) {
			t.Fatal(str)
		}
	}
	press(a, tcell.KeyDown)
	press(a, tcell.KeyEnter)
	if a.busy != "models" {
		t.Fatal(a.busy)
	}
	<-a.jobs
	a.finish(result{key: "models"})
	waitForScan(t, a)
	press(a, tcell.KeyEnter)
	if a.view != pathView {
		t.Fatal(a.view)
	}
	model := filepath.Join(a.cfg.modelsDir, "sample file.gguf")
	if err := os.WriteFile(model, testgguf.File("llama", 0, 1), 0600); err != nil {
		t.Fatal(err)
	}
	typeText(a, model)
	press(a, tcell.KeyEnter)
	a.draw()
	if a.view != modelView || a.cfg.model != "" || !strings.Contains(snapshot(s), "GGUF compatibility") {
		t.Fatal("manual path skipped preview", snapshot(s))
	}
	press(a, tcell.KeyEnter)
	if a.cfg.model != model {
		t.Fatal(a.cfg.model)
	}
	a.finish(result{key: "back"})
	typeText(a, "status")
	press(a, tcell.KeyEnter)
	if a.busy != "status" {
		t.Fatal("status command failed")
	}
	a.finish(result{key: "chat"})
	if a.view == chatView || a.server.proc != nil {
		t.Fatal("opened chat without server")
	}
}

func TestResponsiveLayout(t *testing.T) {
	a, s := testApp(t)
	for _, size := range [][2]int{{20, 8}, {38, 16}, {52, 18}, {65, 19}, {80, 24}, {120, 42}} {
		s.SetSize(size[0], size[1])
		for _, view := range []view{menuView, modelView, pathView, foldersView, addFolderView, chatView, logView, settingsView, runtimeView, engineView, apiModelsView} {
			a.view = view
			a.draw()
			if strings.TrimSpace(snapshot(s)) == "" {
				t.Fatal("blank", size, view)
			}
			x, y, visible := s.GetCursor()
			if visible && (x >= size[0] || y >= size[1]) {
				t.Fatal("cursor overflow")
			}
		}
	}
}

func TestChatControls(t *testing.T) {
	a, s := testApp(t)
	a.finish(result{key: "chat", health: health{ready: true, model: "demo", external: true}})
	typeText(a, "first")
	a.key(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModShift))
	typeText(a, "🙂")
	press(a, tcell.KeyCtrlJ)
	typeText(a, "third")
	a.draw()
	if a.input.text() != "first\n🙂\nthird" {
		t.Fatal(a.input.text())
	}
	if x, y, _ := s.GetCursor(); x != 9 || y != 21 {
		t.Fatal(x, y)
	}
	a.input.clear()
	a.messages = []message{{"user", "question"}, {"assistant", strings.Repeat("answer\n", 40)}}
	a.draw()
	press(a, tcell.KeyPgUp)
	a.draw()
	if a.scroll == 0 || !strings.HasPrefix(snapshot(s), "  LlamaTTY") || !strings.Contains(snapshot(s), "Enter Send") {
		t.Fatal("scroll changed fixed panels")
	}
	typeText(a, "/")
	a.draw()
	if !strings.Contains(snapshot(s), "/clear") {
		t.Fatal("no command palette")
	}
	press(a, tcell.KeyDown)
	press(a, tcell.KeyEnter)
	if len(a.messages) != 0 {
		t.Fatal("clear failed")
	}
	a.messages = []message{{"user", "secret"}}
	press(a, tcell.KeyEsc)
	if a.view != menuView || a.messages != nil || a.attachment != "" {
		t.Fatal("chat retained")
	}
}

func TestChatRoundTrip(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(apiFixture))
	defer api.Close()
	a, screen := testApp(t)
	a.server = newServer(api.Listener.Addr().(*net.TCPAddr).Port)
	health := a.server.check(t.Context())
	a.finish(result{key: "chat", health: health})
	for _, line := range []string{"Hello", "/regen"} {
		typeText(a, line)
		press(a, tcell.KeyEnter)
		deadline := time.After(5 * time.Second)
		for a.stream != nil {
			select {
			case tok := <-a.stream:
				a.receive(tok)
			case <-deadline:
				t.Fatal("chat request timed out")
			}
		}
		a.workers.Wait()
		if len(a.messages) != 2 || a.messages[1].Content != "Hello 🌏" || a.notice != "12.5 tokens/s" {
			t.Fatalf("unexpected chat: %v, %s", a.messages, a.notice)
		}
	}
	typeText(a, "/back")
	press(a, tcell.KeyEnter)
	a.finish(result{key: "back", health: health})
	a.finish(result{key: "chat", health: health})
	a.draw()
	if a.view != chatView || len(a.messages) != 0 || strings.Contains(snapshot(screen), "Hello") {
		t.Fatal("reopened chat should be empty")
	}
}

func TestStreamingScroll(t *testing.T) {
	a, s := testApp(t)
	a.view = chatView
	a.messages = []message{{"assistant", strings.Repeat("before\nafter\n", 30)}}
	a.draw()
	press(a, tcell.KeyPgUp)
	a.draw()
	before := strings.Split(snapshot(s), "\n")[2]
	a.receive(token{text: "new output\n"})
	a.draw()
	if strings.Split(snapshot(s), "\n")[2] != before {
		t.Fatal("streaming moved the visible text while scrolled up")
	}
	press(a, tcell.KeyEnd)
	a.draw()
	if !strings.Contains(snapshot(s), "new output") {
		t.Fatal("End should resume following the stream")
	}
}

func TestEmptyReasoningBlock(t *testing.T) {
	a, _ := testApp(t)
	for body, want := range map[string]string{
		"<think>\n\n</think>\n\nOK": "OK",
		"<think>example</think>":    "<think>example</think>",
		"literal <think></think>":   "literal <think></think>",
	} {
		_, a.cancel = context.WithCancel(t.Context())
		a.messages = []message{{"assistant", body}}
		a.receive(token{done: true})
		if a.messages[0].Content != want {
			t.Errorf("unexpected response %q", a.messages[0].Content)
		}
	}
}

func TestModelDiscoveryAndAttachments(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"sample.GGUF", "ggml-vocab-ignore.gguf", "mmproj-1.gguf", "note.txt", "other.txt"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("hello"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	catalog := engine.Discover(t.Context(), []engine.ModelRoot{{Path: dir}})
	if catalog.Warning != "" || len(catalog.Models) != 1 {
		t.Fatal(catalog)
	}
	c, err := parse([]string{"--model", catalog.Models[0].Path}, io.Discard, "")
	if err != nil || c.modelsDir != dir || c.port != 8080 {
		t.Fatal(c, err)
	}
	if _, err = parse([]string{"--port", "65536"}, io.Discard, ""); err == nil {
		t.Fatal("bad port allowed")
	}
	data, n, err := attachment.ReadText(filepath.Join(dir, "*.txt"), true, attachment.TextLimit)
	if err != nil || n != 2 || strings.Count(data, "hello") != 2 {
		t.Fatal(data, err)
	}
	if _, _, err = attachment.ReadText(filepath.Join(dir, "note.txt"), false, 2); err == nil {
		t.Fatal("size check")
	}
}

func TestUnicode(t *testing.T) {
	lines := wrap("a\x1b界\nb", 2)
	if strings.Join(lines, "|") != "a|界|b" {
		t.Fatal(lines)
	}
	if cells(clip("hello 🙂", 7)) > 7 {
		t.Fatal("clip overflow")
	}
}
