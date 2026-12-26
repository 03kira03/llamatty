// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"llamatty/internal/engine"
	"llamatty/internal/profile"
)

const serverFile = "server.json"

type runtimeSettings struct {
	Address    string            `json:"address"`
	Context    int               `json:"context"`
	Threads    int               `json:"threads"`
	Layers     string            `json:"gpu_layers"`
	KeyCache   string            `json:"cache_type_k"`
	ValueCache string            `json:"cache_type_v"`
	Flash      string            `json:"flash_attention"`
	Mode       string            `json:"mode"`
	KVOffload  bool              `json:"kv_offload"`
	LoRA       []string          `json:"lora"`
	Projector  string            `json:"mmproj"`
	MaxModels  int               `json:"max_models"`
	ModelID    string            `json:"model_id"`
	MCP        string            `json:"mcp_config"`
	Tools      []json.RawMessage `json:"tools"`
	UseKey     bool              `json:"use_api_key"`
	Listen     string            `json:"listen_host"`
}

var modes = []string{"chat", "embeddings", "rerank", "router"}
var flashTypes = []string{"auto", "on", "off"}
var cacheTypes = []string{"f16", "q8_0", "q4_0", "bf16", "f32", "f8_e4m3", "q4_1", "iq4_nl", "q5_0", "q5_1"}

func defaultRuntime() runtimeSettings {
	return runtimeSettings{Address: "http://127.0.0.1:8080", Context: 8192, Layers: "auto", KeyCache: "f16", ValueCache: "f16", Flash: "auto", Mode: "chat", KVOffload: true, MaxModels: 2, LoRA: []string{}, Tools: []json.RawMessage{}}
}

// Separate the client destination from an optional, explicitly wider bind.
// A remote address never causes a local process to bind to the network.
func endpoint(input string) (*url.URL, bool, error) {
	input = strings.TrimSpace(input)
	if !strings.Contains(input, "://") {
		input = "http://" + input
	}
	u, err := url.Parse(input)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/" && strings.TrimRight(u.Path, "/") != "/v1") {
		return nil, false, errors.New("Use host:port or an HTTP(S) server URL without credentials.")
	}
	host := u.Hostname()
	if u.Scheme == "http" && strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip.IsUnspecified() {
		return nil, false, errors.New("Use a destination IP. For LAN binding set listen_host in JSON.")
	}
	port := u.Port()
	if port == "" {
		port = "8080"
		if u.Scheme == "https" {
			port = "443"
		} else if !ip.IsLoopback() {
			port = "80"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return nil, false, errors.New("Port must be 1 to 65535.")
	}
	u.Host = net.JoinHostPort(host, strconv.Itoa(n))
	u.Path, u.RawPath = "", ""
	return u, u.Scheme == "http" && ip.IsLoopback(), nil
}

func (r *runtimeSettings) validate() error {
	u, local, err := endpoint(r.Address)
	if err != nil {
		return err
	}
	r.Address = u.String()
	if r.Context < 1 || r.Context > 16777216 {
		return errors.New("Context must be 1 to 16777216.")
	}
	if r.Threads < 0 || r.Threads > 4096 {
		return errors.New("CPU threads must be 0 to 4096.")
	}
	if r.Layers != "auto" && r.Layers != "all" {
		n, err := strconv.Atoi(r.Layers)
		if err != nil || n < 0 || n > 65535 {
			return errors.New("GPU layers must be auto, all or 0 to 65535.")
		}
		r.Layers = strconv.Itoa(n)
	}
	if !slices.Contains(cacheTypes, r.KeyCache) || !slices.Contains(cacheTypes, r.ValueCache) {
		return errors.New("Invalid cache_type_k or cache_type_v.")
	}
	if !slices.Contains(flashTypes, r.Flash) || !slices.Contains(modes, r.Mode) {
		return errors.New("Invalid flash_attention or mode.")
	}
	if r.MaxModels < 1 || r.MaxModels > 256 {
		return errors.New("max_models must be 1 to 256.")
	}
	if r.Listen != "" && (!local || !r.UseKey || (r.Listen != "0.0.0.0" && r.Listen != "::") || (r.Listen == "::") != (net.ParseIP(u.Hostname()).To4() == nil)) {
		return errors.New("listen_host requires a matching loopback address and use_api_key.")
	}
	if r.UseKey && strings.TrimSpace(profile.Env("API_KEY")) == "" {
		return errors.New("Set LLAMATTY_API_KEY before enabling use_api_key.")
	}
	if r.Mode == "router" && (len(r.LoRA) > 0 || r.Projector != "" || r.MCP != "") {
		return errors.New("Remove per-model LoRA, mmproj and MCP paths for router mode.")
	}
	for _, p := range r.LoRA {
		if p == "" || strings.Contains(p, ",") {
			return errors.New("Invalid LoRA file name.")
		}
	}
	for _, p := range append([]string{r.Projector, r.MCP}, r.LoRA...) {
		if p != "" && !filepath.IsAbs(p) {
			return errors.New("Use absolute paths for LoRA, mmproj and MCP.")
		}
	}
	for _, t := range r.Tools {
		var def struct {
			Type     string
			Function struct{ Name string }
		}
		if json.Unmarshal(t, &def) != nil || def.Type != "function" || def.Function.Name == "" {
			return errors.New("Each tool must be a named function definition.")
		}
	}
	return nil
}

func readRuntime(home string) (runtimeSettings, []byte, error) {
	r := defaultRuntime()
	if home == "" {
		return r, nil, nil
	}
	data, err := os.ReadFile(filepath.Join(profile.Dir(home), serverFile))
	if os.IsNotExist(err) {
		return r, nil, nil
	}
	if err != nil {
		return r, nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&r); err != nil {
		return r, nil, err
	}
	if dec.Decode(new(any)) != io.EOF || !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return r, nil, errors.New("Expected one JSON object.")
	}
	return r, data, r.validate()
}

func (a *app) initRuntime() {
	r, data, err := readRuntime(a.home)
	if err != nil {
		a.notice = "Check server.json (C): " + err.Error()
		r = defaultRuntime()
	}
	if a.cfg.address != "" {
		r.Address = a.cfg.address
	}
	if a.cfg.portSet {
		u, _, _ := endpoint(r.Address)
		u.Host = net.JoinHostPort(u.Hostname(), strconv.Itoa(a.cfg.port))
		r.Address = u.String()
	}
	if a.cfg.ctxSet {
		r.Context = a.cfg.contextSize
	}
	if err := r.validate(); err != nil {
		a.notice = "Server settings: " + err.Error()
		r = defaultRuntime()
	}
	a.setRuntime(r, data)
}

func (a *app) setRuntime(r runtimeSettings, data []byte) {
	u, local, _ := endpoint(r.Address)
	port, _ := strconv.Atoi(u.Port())
	a.cfg.port = port
	a.cfg.contextSize = r.Context
	a.cfg.runtime = r
	a.savedJSON = data
	a.server.http.CloseIdleConnections()
	b := newServer(port)
	b.addr = u.Host
	b.base = r.Address
	b.remote = !local
	b.router = r.Mode == "router"
	if r.UseKey {
		b.apiKey = strings.TrimSpace(profile.Env("API_KEY"))
	}
	a.server = b
	a.state = health{}
	a.apiModel = r.ModelID
}

// The router serves one directory. Choosing a model changes that directory
// without dropping the other discovery roots from the picker.
func (c config) routerDir() string {
	if c.modelChosen {
		return filepath.Dir(c.model)
	}
	return c.modelsDir
}

func (c config) serverArgs(host string) ([]string, error) {
	r := c.runtime
	if r.Mode == "" {
		r = defaultRuntime()
	}
	args := []string{}
	if r.Mode == "router" {
		if c.modelChosen && !strings.EqualFold(filepath.Ext(c.model), ".gguf") {
			return nil, errors.New("Router needs a .gguf folder. Use chat mode for Ollama blobs.")
		}
		dir := c.routerDir()
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return nil, errors.New("Choose a directory with GGUF models first.")
		}
		args = append(args, "--models-dir", dir, "--models-max", strconv.Itoa(r.MaxModels))
	} else {
		if c.model == "" {
			return nil, errors.New("choose a GGUF model first (2)")
		}
		model, err := engine.ModelPath(c.model)
		if err != nil {
			return nil, err
		}
		args = append(args, "--model", model)
	}
	if r.Listen != "" {
		host = r.Listen
	}
	args = append(args, "--host", host, "--port", strconv.Itoa(c.port), "--ctx-size", strconv.Itoa(c.contextSize),
		"--parallel", "1", "--offline", "--no-webui", "--no-agent", "--reasoning", "off", "--cors-origins", "localhost",
		"--gpu-layers", r.Layers, "--cache-type-k", r.KeyCache, "--cache-type-v", r.ValueCache, "--flash-attn", r.Flash)
	if r.Threads > 0 {
		args = append(args, "--threads", strconv.Itoa(r.Threads))
	}
	if !r.KVOffload {
		args = append(args, "--no-kv-offload")
	}
	if r.Mode == "embeddings" {
		args = append(args, "--embedding")
	}
	if r.Mode == "rerank" {
		args = append(args, "--reranking")
	}
	for _, p := range append([]string{r.MCP, r.Projector}, r.LoRA...) {
		if p != "" {
			if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
				return nil, fmt.Errorf("File unavailable: %s", p)
			}
		}
	}
	if len(r.LoRA) > 0 {
		args = append(args, "--lora", strings.Join(r.LoRA, ","))
	}
	if r.Projector != "" {
		args = append(args, "--mmproj", r.Projector)
	}
	if r.MCP != "" {
		args = append(args, "--mcp-servers-config", r.MCP)
	}
	return args, nil
}
