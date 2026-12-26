// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"llamatty/internal/engine"
)

// Retain only the most recent server output, never a log file.
type tailLog struct {
	mu   sync.Mutex
	data []byte
}

const logSize = 64 << 10

func (l *tailLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := len(p)
	if n >= logSize {
		l.data = append(l.data[:0], p[n-logSize:]...)
	} else {
		if drop := len(l.data) + n - logSize; drop > 0 {
			l.data = l.data[:copy(l.data, l.data[drop:])]
		}
		l.data = append(l.data, p...)
	}
	return n, nil
}

func (l *tailLog) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.ToValidUTF8(string(l.data), "�")
}

type child struct {
	cmd  *exec.Cmd
	done chan struct{}
}

type health struct {
	pid, code int
	external  bool
	ready     bool
	model     string
	models    []string
	rss       uint64
}

type server struct {
	base, addr     string
	remote, router bool
	apiKey         string
	http           *http.Client
	log            tailLog
	// Calls to check, start and stop are serialized by the UI worker.
	proc *child
}

func newServer(port int) *server {
	addr := "127.0.0.1:" + strconv.Itoa(port)
	return &server{
		addr: addr, base: "http://" + addr,
		http: &http.Client{
			Transport:     &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: time.Second}).DialContext, ResponseHeaderTimeout: 2 * time.Minute, IdleConnTimeout: 30 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (b *server) do(req *http.Request) (*http.Response, error) {
	if b.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+b.apiKey)
	}
	return b.http.Do(req)
}

func (b *server) get(ctx context.Context, path string, v any) int {
	req, err := http.NewRequestWithContext(ctx, "GET", b.base+path, nil)
	if err != nil {
		return 0
	}
	resp, err := b.do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
	}
	return resp.StatusCode
}

func (b *server) check(parent context.Context) health {
	ctx, cancel := context.WithTimeout(parent, 1200*time.Millisecond)
	defer cancel()
	var h health
	if p := b.proc; p != nil {
		select {
		case <-p.done:
			b.proc = nil
		default:
			h.pid = p.cmd.Process.Pid
			h.rss = engine.ResidentMiB(h.pid)
		}
	}
	var state struct{ Status string }
	h.code = b.get(ctx, "/health", &state)
	h.external = h.pid == 0 && h.code != 0
	h.ready = h.code == 200 && state.Status == "ok"
	if (h.external || b.router) && h.ready {
		var listing struct{ Data []struct{ ID string } }
		if b.get(ctx, "/v1/models", &listing) != 200 || len(listing.Data) == 0 {
			h.ready = false
		} else {
			for _, m := range listing.Data {
				if m.ID != "" {
					h.models = append(h.models, m.ID)
				}
			}
			h.model = filepath.Base(strings.ReplaceAll(listing.Data[0].ID, "\\", "/"))
		}
	}
	return h
}

func (b *server) start(c config, release func()) error {
	if b.proc != nil {
		return errors.New("server is already running")
	}
	if b.remote {
		return errors.New("Remote API is client-only.")
	}
	host, _, err := net.SplitHostPort(b.addr)
	if err != nil {
		return err
	}
	args, err := c.serverArgs(host)
	if err != nil {
		return err
	}
	exe, err := engine.ServerPath(c.server)
	if err != nil {
		return err
	}
	// A non-HTTP listener can also occupy the requested port.
	ln, err := net.Listen("tcp", b.addr)
	if err != nil {
		return fmt.Errorf("cannot bind %s: %w", b.addr, err)
	}
	ln.Close()
	cmd := exec.Command(exe, args...)
	if c.runtime.Listen != "" && b.apiKey == "" {
		return errors.New("LAN binding requires an API key.")
	}
	if b.apiKey != "" {
		cmd.Env = append(os.Environ(), "LLAMA_API_KEY="+b.apiKey)
	}
	engine.Prepare(cmd)
	b.log.mu.Lock()
	b.log.data = nil
	b.log.mu.Unlock()
	cmd.Stdout = &b.log
	cmd.Stderr = &b.log
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return err
	}
	p := &child{cmd: cmd, done: make(chan struct{})}
	b.proc = p
	go func() {
		if err := cmd.Wait(); err != nil {
			fmt.Fprintf(&b.log, "\nProcess ended: %s\n", err)
		}
		release()
		close(p.done)
	}()
	return nil
}

func (b *server) stop() {
	p := b.proc
	if p == nil {
		return
	}
	select {
	case <-p.done:
	default:
		_ = engine.Terminate(p.cmd)
		select {
		case <-p.done:
		case <-time.After(4 * time.Second):
			_ = p.cmd.Process.Kill()
			<-p.done
		}
	}
	b.proc = nil
	b.http.CloseIdleConnections()
}

func (b *server) action(ctx context.Context, c config, key string) (health, error) {
	h := b.check(ctx)
	if key != "start" && key != "restart" && key != "stop" {
		return h, nil
	}
	if h.external {
		if !b.remote {
			return h, errors.New("Stop the external server outside LlamaTTY or change port (C).")
		}
		return h, errors.New("Manage the remote server on its host.")
	}
	if key == "start" && h.pid != 0 {
		return h, errors.New("already running. Use Restart (5).")
	}
	// Recheck before stopping a working process, including for --model
	// and the auto-selected first GGUF. Router models belong to llama.cpp.
	release := func() {}
	if key != "stop" && c.runtime.Mode != "router" && c.model != "" {
		var err error
		c.model, release, err = engine.PrepareGGUF(c.model)
		if err != nil {
			return h, fmt.Errorf("Choose another model (2): %w", err)
		}
	}
	if key != "start" {
		b.stop()
	}
	if key == "stop" || ctx.Err() != nil {
		release()
	} else if err := b.start(c, release); err != nil {
		release()
		return b.check(ctx), err
	}
	return b.check(ctx), nil
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func chatPayload(history []message, g *generation, opts ...requestOptions) ([]byte, error) {
	originalLen := len(history)
	payload := map[string]any{"stream": true, "cache_prompt": false, "timings_per_token": true}
	if g != nil {
		payload["temperature"] = g.Temp
		payload["top_p"] = g.TopP
		payload["top_k"] = g.TopK
		payload["min_p"] = g.MinP
		payload["repeat_penalty"] = g.Penalty
		if g.Limit > 0 {
			payload["max_tokens"] = g.Limit
		}
		if g.Seed >= 0 {
			payload["seed"] = g.Seed
		}
		payload["chat_template_kwargs"] = map[string]bool{"enable_thinking": g.Thinking}
		if g.Prompt != "" {
			history = append([]message{{"system", g.Prompt}}, history...)
		}
	}
	payload["messages"] = history
	if len(opts) > 0 {
		opts[0].addTo(payload, history, len(history)-originalLen)
	}
	return json.Marshal(payload)
}

func (b *server) stream(ctx context.Context, history []message, g *generation, emit func(string), opts ...requestOptions) (float64, error) {
	var opt requestOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.mode == "embeddings" || opt.mode == "rerank" {
		if len(history) == 0 {
			return 0, errors.New("Input required.")
		}
		return 0, b.vectorRequest(ctx, opt, history[len(history)-1].Content, emit)
	}
	body, err := chatPayload(history, g, opt)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", b.base+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := b.do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		var payload struct{ Error struct{ Message string } }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&payload)
		return 0, fmt.Errorf("%s %s", resp.Status, payload.Error.Message)
	}
	return readStream(resp.Body, emit, opt.usage)
}
