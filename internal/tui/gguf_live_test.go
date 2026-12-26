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

// These downloads are only available in the opt-in test binary.
type smokeModel struct {
	id, arch, repo, file, revision, digest string
	size                                   int64
}

var smokeModels = []smokeModel{
	{
		id: "smollm2", arch: "llama", size: 144811072,
		repo: "lmstudio-community/SmolLM2-135M-Instruct-GGUF", file: "SmolLM2-135M-Instruct-Q8_0.gguf",
		revision: "04f7f8a05a8e4bc208e88d11e8c9122be36c2f9b",
		digest:   "40f7094960b6ede829145d102ca79451b364b27d9d8694d4406e002024cff357",
	},
	{
		id: "qwen3", arch: "qwen3", size: 396705472,
		repo: "unsloth/Qwen3-0.6B-GGUF", file: "Qwen3-0.6B-Q4_K_M.gguf",
		revision: "50968a4468ef4233ed78cd7c3de230dd1d61a56b",
		digest:   "ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a",
	},
	{
		id: "gemma3", arch: "gemma3", size: 253115424,
		repo: "unsloth/gemma-3-270m-it-GGUF", file: "gemma-3-270m-it-Q4_K_M.gguf",
		revision: "c90975dbd40c0c7b275fefaae758c3415c906238",
		digest:   "b1baabd6b729e4041822220d3e648e00d99cac5df86b10dffb77bcccf0688e39",
	},
}

func downloadSmokeModel(t *testing.T, dir string, m smokeModel) string {
	t.Helper()
	url := "https://huggingface.co/" + m.repo + "/resolve/" + m.revision + "/" + m.file
	file, size, digest := m.file, m.size, m.digest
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
	selected := os.Getenv("LLAMATTY_GGUF_CASE")
	var cases []smokeModel
	for _, m := range smokeModels {
		if selected == "" || selected == m.id {
			cases = append(cases, m)
		}
	}
	if len(cases) == 0 {
		t.Fatalf("unknown LLAMATTY_GGUF_CASE %q", selected)
	}
	home := t.TempDir()
	exe, err := engine.Install(t.Context(), home, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Verified llama-server %s on %s", engine.Build, engine.Platform)
	for _, m := range cases {
		t.Run(m.id, func(t *testing.T) { runSmokeChat(t, exe, m) })
	}
}

// Exercise a different local library layout for each real GGUF, without
// requiring other model managers or touching their actual caches.
func smokeLibrary(t *testing.T, home string, m smokeModel) (string, string) {
	t.Helper()
	var dir, source string
	switch m.id {
	case "smollm2":
		dir = filepath.Join(home, ".lmstudio", "models", filepath.FromSlash(m.repo))
		source = "LM Studio"
	case "gemma3":
		dir = filepath.Join(os.Getenv("HF_HUB_CACHE"), "models--"+strings.ReplaceAll(m.repo, "/", "--"), "snapshots", m.revision)
		source = "Hugging Face"
	case "qwen3":
		root := os.Getenv("OLLAMA_MODELS")
		dir = filepath.Join(root, "blobs")
		source = "Ollama"
		writeManifest(t, root, m.id, m.digest)
	default:
		t.Fatal("missing test layout for " + m.id)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := downloadSmokeModel(t, dir, m)
	if source == "Ollama" {
		blob := filepath.Join(dir, "sha256-"+m.digest)
		if err := os.Rename(path, blob); err != nil {
			t.Fatal(err)
		}
		path = blob
	}
	return path, source
}

func runSmokeChat(t *testing.T, exe string, m smokeModel) {
	a, screen := testApp(t)
	model, source := smokeLibrary(t, a.home, m)
	info, err := engine.InspectGGUF(model)
	if err != nil || info.Arch != m.arch || !info.ChatTemplate {
		t.Fatalf("expected %s chat model, got %+v (%v)", m.arch, info, err)
	}
	t.Logf("Model check: %+v", info)
	settings := defaultRuntime()
	settings.Address = fmt.Sprintf("http://127.0.0.1:%d", freePort(t))
	settings.Context, settings.Threads, settings.Layers = 512, 2, "0"
	a.setRuntime(settings, nil)
	a.cfg.server = exe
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
	menu("2")
	waitForScan(t, a)
	if a.view != modelView || len(a.files) != 1 || a.files[0].Source != source {
		t.Fatalf("expected a model from %s: %+v", source, a.files)
	}
	a.draw()
	t.Logf("Discovered %s via %s", a.files[0].Name, source)
	if !strings.Contains(snapshot(screen), m.arch) {
		t.Fatal(snapshot(screen))
	}
	press(a, tcell.KeyEnter)
	wait()
	if a.view != menuView || a.cfg.model != model {
		t.Fatal("model selection failed", a.notice)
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
