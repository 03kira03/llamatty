// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"llamatty/internal/engine"

	"github.com/gdamore/tcell/v2"
)

var updatePreviews = flag.Bool("update-previews", false, "refresh README and SVG previews from the terminal UI")

func TestReadmeMenu(t *testing.T) {
	a, s := testApp(t)
	s.SetSize(80, 24)
	a.cfg.model = "Qwen3-14B-Q6_K.gguf"
	a.cfg.server = "llama-server"
	a.state = health{pid: 4312, code: 200, ready: true, rss: 11834}
	a.draw()
	lines := strings.Split(strings.TrimSuffix(snapshot(s), "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	for _, path := range []string{"../../README.md", "../../docs/guide.ru.md"} {
		checkMenu(t, path, lines)
	}
	if !*updatePreviews {
		return
	}
	savePreview(t, s, "menu")
	a.state = health{}
	a.openSettings()
	a.draw()
	savePreview(t, s, "generation")
	a.openRuntime()
	a.draw()
	savePreview(t, s, "server")
	a.cfg.server = ""
	a.openEngine()
	a.draw()
	savePreview(t, s, "setup")
	a.view = modelView
	a.cfg.modelsDir = "~/.llamatty/models"
	a.home = ""
	a.files = []engine.Model{
		{Path: "~/.llamatty/models/Qwen3-0.6B-Q4_K_M.gguf", Name: "Qwen3-0.6B-Q4_K_M.gguf", Source: "Local"},
		{Name: "qwen3:4b", Source: "Ollama"},
		{Name: "SmolLM2-135M-Instruct-Q8_0.gguf", Source: "LM Studio"},
		{Name: "gemma-3-270m-it-Q4_K_M.gguf", Source: "Hugging Face"},
	}
	a.check = modelCheck{path: a.files[0].Path, ram: 32 << 30, info: engine.GGUFInfo{
		Arch: "qwen3", Quant: "Q4_K_M", Version: 3, Parameters: 596049920,
		Bytes: 396705472, Context: 40960, ChatTemplate: true, Parts: 1,
	}}
	a.draw()
	savePreview(t, s, "compatibility")
}

func savePreview(t *testing.T, s tcell.SimulationScreen, name string) {
	t.Helper()
	frame, w, h := s.GetContents()
	f, err := os.Create("../../docs/" + name + ".svg")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	fmt.Fprintln(f, `<svg xmlns="http://www.w3.org/2000/svg" width="856" height="512" viewBox="0 0 856 512">
<title>LlamaTTY / `+name+`</title>
<rect width="856" height="512" rx="14" fill="#100e18"/>
<g font-family="ui-monospace,Menlo,Consolas,monospace" font-size="16" xml:space="preserve" style="white-space:pre">`)

	for y := 0; y < h; y++ {
		for x := 0; x < w; {
			cell := frame[y*w+x]
			fg, bg, attrs := cell.Style.Decompose()
			n := 1
			for x+n < w && frame[y*w+x+n].Style == cell.Style {
				n++
			}
			px, py := 28+x*10, 16+y*20
			if bg.Hex() >= 0 {
				fmt.Fprintf(f, `<rect x="%d" y="%d" width="%d" height="20" fill="#%06x"/>`+"\n", px, py, n*10, bg.Hex())
			}
			var line strings.Builder
			for i := 0; i < n; i++ {
				str := string(frame[y*w+x+i].Runes)
				if str == "" {
					str = " "
				}
				line.WriteString(str)
			}
			if strings.TrimSpace(line.String()) != "" {
				weight := ""
				if attrs&tcell.AttrBold != 0 {
					weight = ` font-weight="bold"`
				}
				fmt.Fprintf(f, `<text x="%d" y="%d" textLength="%d" lengthAdjust="spacingAndGlyphs" fill="#%06x"%s>`, px, py+15, n*10, fg.Hex(), weight)
				xml.EscapeText(f, []byte(strings.ReplaceAll(line.String(), " ", "\u00a0")))
				fmt.Fprintln(f, "</text>")
			}
			x += n
		}
	}
	x, y, visible := s.GetCursor()
	if visible {
		fmt.Fprintf(f, `<rect x="%d" y="%d" width="9" height="19" fill="#a6a0be"/>`+"\n", 28+10*x, 16+20*y)
	}
	fmt.Fprintln(f, "</g>\n</svg>")
}

func checkMenu(t *testing.T, path string, lines []string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const start = "<!-- menu:start -->"
	const end = "<!-- menu:end -->"
	prefix, rest, found := strings.Cut(string(data), start)
	_, suffix, closed := strings.Cut(rest, end)
	if !found || !closed {
		t.Fatal("missing README menu markers")
	}
	expected := prefix + start + "\n```text\n" + strings.Join(lines, "\n") + "\n```\n" + end + suffix
	if !*updatePreviews {
		if string(data) != expected {
			t.Fatalf("%s menu changed. Run go test ./internal/tui -run TestReadmeMenu -update-previews", path)
		}
		return
	}
	if err := os.WriteFile(path, []byte(expected), 0644); err != nil {
		t.Fatal(err)
	}
}
