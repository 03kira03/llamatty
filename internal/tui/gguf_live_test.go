// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"llamatty/internal/engine"

	"github.com/gdamore/tcell/v2"
)

// Test-only fixture. Neither normal tests nor the application download models.
func downloadSmokeModel(t *testing.T, dir string) string {
	t.Helper()
	const file = "SmolLM2-135M-Instruct-Q8_0.gguf"
	const revision = "04f7f8a05a8e4bc208e88d11e8c9122be36c2f9b"
	const size = 144811072
	const digest = "40f7094960b6ede829145d102ca79451b364b27d9d8694d4406e002024cff357"
	const url = "https://huggingface.co/lmstudio-community/SmolLM2-135M-Instruct-GGUF/resolve/" + revision + "/" + file
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("model download: %s", resp.Status)
	}
	dest := filepath.Join(dir, file)
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, size+1))
	closeErr := f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if n != size || fmt.Sprintf("%x", hash.Sum(nil)) != digest {
		t.Fatal("wrong GGUF size or SHA-256")
	}
	t.Logf("Verified %s (%d bytes)", file, n)
	return dest
}

func TestGGUFChat(t *testing.T) {
	if os.Getenv("LLAMATTY_GGUF_SMOKE") != "1" {
		t.Skip("opt in to a real model download with LLAMATTY_GGUF_SMOKE=1")
	}
	// Never invoke a system package manager from a test.
	if _, _, ok := engine.PackageInfo(); !ok {
		t.Fatalf("no pinned server for %s", engine.Platform)
	}
	a, screen := testApp(t)
	home := t.TempDir()
	exe, err := engine.Install(t.Context(), home, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Verified llama-server %s on %s", engine.Build, engine.Platform)
	model := downloadSmokeModel(t, home)
	settings := defaultRuntime()
	settings.Address = fmt.Sprintf("http://127.0.0.1:%d", freePort(t))
	settings.Context, settings.Threads, settings.Layers = 512, 2, "0"
	a.setRuntime(settings, nil)
	a.cfg.server, a.cfg.model = exe, model
	a.generation.Temp, a.generation.Limit, a.tuned = 0, 24, true

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	a.ctx = ctx
	a.workers.Add(1)
	go a.worker()
	defer func() { cancel(); a.workers.Wait() }()
	wait := func() {
		t.Helper()
		select {
		case res := <-a.results:
			if res.err != nil {
				t.Fatal(res.err)
			}
			a.finish(res)
		case <-ctx.Done():
			t.Fatalf("timeout: %s", a.server.log.text())
		}
	}
	menu := func(command string) {
		t.Helper()
		typeText(a, command)
		press(a, tcell.KeyEnter)
		wait()
	}
	menu("3")
	for a.state.pid > 0 && !a.state.ready {
		time.Sleep(150 * time.Millisecond)
		a.poll()
		wait()
	}
	if a.state.pid == 0 || !a.state.ready || a.state.external {
		t.Fatalf("managed server failed: %s", a.server.log.text())
	}
	menu("1")
	if a.view != chatView {
		t.Fatal("failed to open chat", a.notice)
	}
	typeText(a, "Name one color of the sky.")
	press(a, tcell.KeyEnter)
	chunks := 0
	for a.stream != nil {
		select {
		case tok, open := <-a.stream:
			if !open {
				t.Fatal("stream ended without a final event")
			}
			if tok.err != nil {
				t.Fatal(tok.err)
			}
			if tok.text != "" {
				chunks++
			}
			a.receive(tok)
		case <-ctx.Done():
			t.Fatal("generation timed out")
		}
	}
	if chunks == 0 || len(a.messages) != 2 || a.messages[1].Role != "assistant" || strings.TrimSpace(a.messages[1].Content) == "" {
		t.Fatal("no generated text", a.notice)
	}
	a.draw()
	if !strings.Contains(snapshot(screen), "> Assistant") {
		t.Fatal("assistant turn missing from screen")
	}
	t.Logf("Received %d nonempty stream chunks. %s", chunks, a.notice)
	press(a, tcell.KeyEsc)
	wait()
	if a.view != menuView || len(a.messages) != 0 {
		t.Fatal("chat state was retained")
	}
	menu("4")
	if a.state.pid != 0 || a.state.ready || a.state.external {
		t.Fatal("server still running")
	}
	t.Log("Server stopped and chat cleared")
}
