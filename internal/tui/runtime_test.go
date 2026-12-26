// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llamatty/internal/attachment"
	"llamatty/internal/engine"
	"llamatty/internal/profile"

	"github.com/gdamore/tcell/v2"
)

func TestServerSettings(t *testing.T) {
	a, s := testApp(t)
	typeText(a, "c")
	press(a, tcell.KeyEnter)
	j := <-a.jobs
	a.finish(result{key: j.key})
	if a.view != runtimeView {
		t.Fatal("C not mapped")
	}
	for _, size := range [][2]int{{38, 16}, {80, 24}} {
		s.SetSize(size[0], size[1])
		a.draw()
		if !strings.Contains(snapshot(s), "Esc") {
			t.Fatal(snapshot(s))
		}
	}
	press(a, tcell.KeyEnter)
	typeText(a, "127.0.0.1:19321")
	press(a, tcell.KeyEnter)
	press(a, tcell.KeyDown)
	press(a, tcell.KeyRight)
	typeText(a, "s")
	if a.view != menuView || a.server.addr != "127.0.0.1:19321" || a.cfg.contextSize != 9216 {
		t.Fatal(a.notice, a.server.addr, a.cfg.contextSize)
	}
	<-a.jobs
	a.initRuntime()
	if a.server.addr != "127.0.0.1:19321" {
		t.Fatal("address not persisted")
	}
	a.openRuntime()
	if err := profile.Store(a.home, serverFile, []byte(`{"mode":"router","address":"https://example.org:8443","max_models":3}`)); err != nil {
		t.Fatal(err)
	}
	typeText(a, "s")
	if !strings.Contains(a.notice, "changed") {
		t.Fatal("clobbered external change")
	}
	typeText(a, "r")
	if !a.server.remote || a.cfg.runtime.MaxModels != 3 || !a.server.router {
		t.Fatal(a.notice)
	}
	<-a.jobs
	if a.server.start(a.cfg, func() {}) == nil {
		t.Fatal("remote api started a process")
	}
	a.openRuntime()
	if err := profile.Store(a.home, serverFile, []byte(`{"threds": 1}`)); err != nil {
		t.Fatal(err)
	}
	typeText(a, "r")
	if !a.server.remote || a.view != runtimeView || !strings.Contains(a.notice, "threds") {
		t.Fatal("invalid reload")
	}
}

func TestRuntimeValidation(t *testing.T) {
	for _, s := range []string{"", "0.0.0.0:123", "ftp://example.org", "https://user:pass@example.org", "http://host:99999", "[::]:8080", "host:8080/unknown"} {
		if _, _, err := endpoint(s); err == nil {
			t.Fatal("accepted", s)
		}
	}
	for _, s := range []string{"localhost:8000", "[::1]:9111", "http://127.0.0.2:8080/v1"} {
		if _, local, err := endpoint(s); err != nil || !local {
			t.Fatal(s, err)
		}
	}
	r := defaultRuntime()
	r.Listen = "0.0.0.0"
	if r.validate() == nil {
		t.Fatal("wide bind without key")
	}
	r.UseKey = true
	t.Setenv("LLAMATTY_API_KEY", "")
	if r.validate() == nil {
		t.Fatal("key missing")
	}
	t.Setenv("LLAMATTY_API_KEY", "test")
	if err := r.validate(); err != nil {
		t.Fatal(err)
	}
	a, _ := testApp(t)
	a.cfg.server = engine.ServerName()
	a.cfg.runtime = r
	a.begin("start")
	if a.pendingStart == "" || len(a.jobs) != 0 {
		t.Fatal("confirmation missing")
	}
	a.paste = true
	typeText(a, "y")
	a.paste = false
	typeText(a, "n")
	if a.pendingStart != "" || len(a.jobs) != 0 {
		t.Fatal("cancel failed")
	}
}

func TestServerFlags(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "example file.gguf")
	if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	r := defaultRuntime()
	r.Threads = 5
	r.Layers = "12"
	r.Flash = "on"
	r.KeyCache = "q8_0"
	r.KVOffload = false
	r.LoRA = []string{file}
	r.Projector = file
	r.MCP = file
	c := config{runtime: r, model: file, modelsDir: d, contextSize: 8192, port: 8083}
	for _, mode := range modes {
		c.runtime.Mode = mode
		if mode == "router" {
			c.runtime.LoRA = nil
			c.runtime.Projector = ""
			c.runtime.MCP = ""
		}
		if err := c.runtime.validate(); err != nil {
			t.Fatal(err)
		}
		args, err := c.serverArgs("127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		line := strings.Join(args, " ")
		flags := []string{"--threads 5", "--gpu-layers 12", "--cache-type-k q8_0", "--no-kv-offload", "--flash-attn on", "--port 8083", "--offline", "--no-agent"}
		switch mode {
		case "router":
			flags = append(flags, "--models-dir "+d, "--models-max 2")
			if strings.Contains(line, "--model ") {
				t.Fatal(line)
			}
		case "embeddings":
			flags = append(flags, "--embedding")
		case "rerank":
			flags = append(flags, "--reranking")
		default:
			flags = append(flags, "--lora "+file, "--mmproj "+file, "--mcp-servers-config "+file)
		}
		for _, flag := range flags {
			if !strings.Contains(line, flag) {
				t.Fatal(flag, line)
			}
		}
	}
}

func TestMediaAndTools(t *testing.T) {
	a, _ := testApp(t)
	a.view = chatView
	for _, ext := range []string{"png", "wav", "mp4"} {
		f := filepath.Join(t.TempDir(), "example."+ext)
		if err := os.WriteFile(f, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
		a.input.set("/attach " + f)
		a.submit()
		if _, _, err := attachment.ReadMedia(f, 1); err == nil {
			t.Fatal("size check")
		}
	}
	if len(a.pendingMedia) != 3 {
		t.Fatal(a.notice)
	}
	g := defaults
	g.Prompt = "test"
	o := requestOptions{model: "my-model", tools: []json.RawMessage{json.RawMessage(`{"type":"function","function":{"name":"lookup"}}`)}, parts: map[int][]attachment.Media{0: a.pendingMedia}}
	data, err := chatPayload([]message{{"user", "Hello"}}, &g, o)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"image_url", "input_audio", "input_video", "lookup", "my-model", "base64,ZGF0YQ=="} {
		if !strings.Contains(string(data), key) {
			t.Fatal(key)
		}
	}
	a.input.set("/clear")
	a.submit()
	if len(a.pendingMedia) > 0 || a.mediaBytes != 0 {
		t.Fatal("retained media")
	}
	var used int
	var out strings.Builder
	_, err = readStream(strings.NewReader(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"lookup"}}]}}]}
data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{}"}}]}}]}
data: {"usage":{"total_tokens":25}}
data: [DONE]
`), func(s string) { out.WriteString(s) }, &used)
	if err != nil || used != 25 || !strings.Contains(out.String(), "lookup / not executed") || !strings.Contains(out.String(), "{}") {
		t.Fatal(err, used, out.String())
	}
}

func TestVectorAPIs(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			w.WriteHeader(401)
			return
		}
		var p map[string]any
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/v1/embeddings":
			if p["input"] != "sample" {
				t.Error(p)
			}
			fmt.Fprint(w, `{"data":[{"embedding":[1,2,3]}]}`)
		case "/v1/rerank":
			if p["query"] != "query" {
				t.Error(p)
			}
			fmt.Fprint(w, `{"results":[{"index":1,"relevance_score":0.95}]}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer api.Close()
	b := newServer(8080)
	b.base = api.URL
	b.apiKey = "test"
	for _, tc := range [][3]string{{"embeddings", "sample", "3 dimensions"}, {"rerank", "query\nA\nB", "0.9500   B"}} {
		var out strings.Builder
		_, err := b.stream(t.Context(), []message{{"user", tc[1]}}, nil, func(s string) { out.WriteString(s) }, requestOptions{mode: tc[0]})
		if err != nil || !strings.Contains(out.String(), tc[2]) {
			t.Fatal(err, out.String())
		}
	}
}

func TestExampleServerConfig(t *testing.T) {
	data, err := os.ReadFile("../../docs/server.example.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := profile.Store(dir, serverFile, data); err != nil {
		t.Fatal(err)
	}
	r, _, err := readRuntime(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Address != defaultRuntime().Address || r.Mode != "chat" || r.MCP != "" || r.Listen != "" {
		t.Fatal("unsafe example")
	}
}
