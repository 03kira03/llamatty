// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"llamatty/internal/testgguf"
)

// Re-exec the test binary as a loopback-only fake backend. No GGUF or GPU needed.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--model" && os.Getenv("TUI_TEST_CHILD") == "yes" {
		args := os.Args[1:]
		value := func(k string) string {
			for i, flag := range args {
				if flag == k && i+1 < len(args) {
					return args[i+1]
				}
			}
			return ""
		}
		if value("--host") != "127.0.0.1" || value("--ctx-size") != "8192" || value("--model") != os.Getenv("TUI_TEST_MODEL") {
			os.Exit(3)
		}
		for _, arg := range []string{"--offline", "--no-webui", "--no-agent"} {
			if !strings.Contains(strings.Join(args, " "), arg) {
				os.Exit(4)
			}
		}
		fmt.Fprintln(os.Stderr, "test server started")
		if err := http.ListenAndServe("127.0.0.1:"+value("--port"), http.HandlerFunc(apiFixture)); err != nil {
			os.Exit(5)
		}
		return
	}
	os.Exit(m.Run())
}

func apiFixture(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/health":
		fmt.Fprint(w, `{"status":"ok"}`)
	case "/v1/models":
		fmt.Fprint(w, `{"data":[{"id":"models/demo.gguf"}]}`)
	case "/v1/chat/completions":
		var req struct {
			Messages []message
			Stream   bool
			Cache    bool `json:"cache_prompt"`
		}
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil || !req.Stream || req.Cache || len(req.Messages) == 0 || req.Messages[0].Role != "user" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Hello "}}]}`)
		w.(http.Flusher).Flush()
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"🌏"},"finish_reason":"stop"}],"timings":{"predicted_per_second":12.5}}`)
		fmt.Fprintln(w, "data: [DONE]")
	default:
		http.NotFound(w, r)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func awaitReady(t *testing.T, b *server, c config, action string) health {
	t.Helper()
	h, err := b.action(t.Context(), c, action)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200 && h.pid != 0 && !h.ready; i++ {
		time.Sleep(50 * time.Millisecond)
		h = b.check(t.Context())
	}
	if !h.ready || h.pid == 0 || h.external {
		t.Fatalf("bad health %+v, log %s", h, b.log.text())
	}
	return h
}

func TestManagedLifecycle(t *testing.T) {
	serverBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := config{server: serverBin, port: freePort(t), model: filepath.Join(t.TempDir(), "test model.gguf"), contextSize: 8192}
	if err = os.WriteFile(c.model, testgguf.File("llama", 0, 1), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TUI_TEST_MODEL", c.model)
	t.Setenv("TUI_TEST_CHILD", "yes")
	b := newServer(c.port)
	defer b.stop()
	h := awaitReady(t, b, c, "start")
	if _, err = b.action(t.Context(), c, "start"); err == nil {
		t.Fatal("double start allowed")
	}
	var output strings.Builder
	speed, err := b.stream(t.Context(), []message{{"user", "Hi"}}, nil, func(s string) { output.WriteString(s) })
	if err != nil || speed != 12.5 || output.String() != "Hello 🌏" {
		t.Fatalf("stream %v %v %q", err, speed, output.String())
	}
	if b.check(t.Context()).pid != h.pid {
		t.Fatal("chat restarted server")
	}
	old := b.proc
	if err = os.WriteFile(c.model, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if state, err := b.action(t.Context(), c, "restart"); err == nil || state.pid != h.pid || b.proc != old || !b.check(t.Context()).ready {
		t.Fatal("invalid replacement stopped the working server", err, state)
	}
	if err = os.WriteFile(c.model, testgguf.File("llama", 0, 1), 0600); err != nil {
		t.Fatal(err)
	}
	awaitReady(t, b, c, "restart")
	if old == b.proc {
		t.Fatal("did not restart")
	}
	state, err := b.action(t.Context(), c, "stop")
	if err != nil || state.pid != 0 || state.ready || !strings.Contains(b.log.text(), "test server started") {
		t.Fatal("stop or log failed", state, err)
	}
}

func TestUnmanagedServer(t *testing.T) {
	ext := httptest.NewServer(http.HandlerFunc(apiFixture))
	defer ext.Close()
	b := newServer(ext.Listener.Addr().(*net.TCPAddr).Port)
	for _, cmd := range []string{"start", "stop", "restart"} {
		h, err := b.action(t.Context(), config{}, cmd)
		if err == nil || !h.ready || !h.external || h.model != "demo.gguf" {
			t.Fatal(cmd, h, err)
		}
	}
	b.stop()
	if !b.check(t.Context()).ready {
		t.Fatal("external server was stopped")
	}
}

func TestLoopbackOnly(t *testing.T) {
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Error("redirect followed")
		}
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer ext.Close()
	b := newServer(ext.Listener.Addr().(*net.TCPAddr).Port)
	if b.http.Transport.(*http.Transport).Proxy != nil || !strings.HasPrefix(b.base, "http://127.0.0.1:") {
		t.Fatal("unexpected proxy or host")
	}
	if h := b.check(t.Context()); h.ready || h.code != 302 {
		t.Fatal(h)
	}
}

func TestCancelledStream(t *testing.T) {
	started := make(chan struct{})
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer ext.Close()
	b := newServer(ext.Listener.Addr().(*net.TCPAddr).Port)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	go func() {
		select {
		case <-started:
			cancel()
		case <-ctx.Done():
		}
	}()
	_, err := b.stream(ctx, nil, nil, func(string) {})
	if err == nil || ctx.Err() != context.Canceled {
		t.Fatal(err, ctx.Err())
	}
}

func TestBrokenStreams(t *testing.T) {
	for _, s := range []string{"", "data: invalid", "data: {\"error\":{\"message\":\"failed\"}}", "data: {\"choices\":[]}"} {
		if _, err := readStream(strings.NewReader(s), func(string) {}); err == nil {
			t.Fatal(s)
		}
	}
}

func TestLogBound(t *testing.T) {
	var l tailLog
	for _, n := range []int{20, logSize + 5, 10, logSize - 3} {
		_, _ = l.Write([]byte(strings.Repeat("x", n) + "ok"))
		if len(l.data) > logSize || !strings.HasSuffix(l.text(), "ok") {
			t.Fatal(n)
		}
	}
}
