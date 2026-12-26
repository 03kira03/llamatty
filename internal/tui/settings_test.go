// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llamatty/internal/profile"

	"github.com/gdamore/tcell/v2"
)

func TestSettingsMenu(t *testing.T) {
	a, s := testApp(t)
	a.home = t.TempDir()
	a.generation = defaults
	a.tuned = false
	typeText(a, "8")
	press(a, tcell.KeyEnter)
	if a.busy != "settings" {
		t.Fatal(a.busy)
	}
	<-a.jobs
	a.finish(result{key: "settings"})
	a.draw()
	if a.view != settingsView || !strings.Contains(snapshot(s), "Temperature") {
		t.Fatal(snapshot(s))
	}
	press(a, tcell.KeyRight)
	press(a, tcell.KeyEsc)
	if a.tuned || a.generation != defaults || a.view != menuView {
		t.Fatal("cancel applied changes")
	}
	a.openSettings()
	press(a, tcell.KeyRight)
	if math.Abs(a.settings.draft.Temp-0.85) > 1e-6 {
		t.Fatal("failed to adjust temperature")
	}
	press(a, tcell.KeyEnter)
	press(a, tcell.KeyCtrlU)
	typeText(a, "NaN")
	press(a, tcell.KeyEnter)
	if !a.settings.editing || a.notice == "" {
		t.Fatal("NaN accepted")
	}
	press(a, tcell.KeyCtrlU)
	typeText(a, "0")
	press(a, tcell.KeyEnter)
	for i := 0; i < thinkingIndex; i++ {
		press(a, tcell.KeyDown)
	}
	press(a, tcell.KeyEnter)
	press(a, tcell.KeyDown)
	press(a, tcell.KeyEnter)
	typeText(a, "private session prompt")
	press(a, tcell.KeyEnter)
	typeText(a, "s")
	if !a.tuned || a.generation.Temp != 0 || !a.generation.Thinking || a.generation.Prompt != "private session prompt" {
		t.Fatal(a.notice, a.generation)
	}
	data, err := os.ReadFile(filepath.Join(profile.Dir(a.home), settingsFile))
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatal(err, string(data))
	}
	g, ok, err := readGeneration(a.home)
	if err != nil || !ok || g.Temp != 0 || !g.Thinking || g.Prompt != "" {
		t.Fatal(err, g)
	}
	a.openSettings()
	typeText(a, "rs")
	if a.generation != defaults {
		t.Fatal("reset failed")
	}
}

func TestGenerationPayload(t *testing.T) {
	history := []message{{"user", "hi"}}
	g := generation{Temp: 0, TopK: 0, TopP: .76, MinP: 0, Penalty: 1.15, Seed: 0, Limit: 15, Thinking: true, Prompt: "Guide"}
	raw, err := chatPayload(history, &g)
	var body map[string]any
	if err != nil || json.Unmarshal(raw, &body) != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]float64{"temperature": 0, "top_k": 0, "top_p": .76, "min_p": 0, "repeat_penalty": 1.15, "max_tokens": 15, "seed": 0} {
		if body[k] != v {
			t.Fatal(k, body[k])
		}
	}
	if !strings.Contains(string(raw), `"enable_thinking":true`) || !strings.Contains(string(raw), `"messages":[{"role":"system","content":"Guide"},{"role":"user","content":"hi"}]`) || history[0].Role != "user" {
		t.Fatal(string(raw))
	}
	raw, _ = chatPayload(history, nil)
	if strings.Contains(string(raw), "temperature") || strings.Contains(string(raw), "system") {
		t.Fatal("unexpected override")
	}
}

func TestSettingsBounds(t *testing.T) {
	g := defaults
	for i, v := range []string{"-1", "1.01", "12.5", "NaN", "0", "-2", "2147483648"} {
		if g.set(i, v) == nil {
			t.Fatal(i, v)
		}
	}
	if err := g.set(promptIndex, strings.Repeat("X", 4097)); err == nil {
		t.Fatal("long prompt")
	}
	home := t.TempDir()
	if err := profile.Store(home, settingsFile, []byte(`{"temperature":5}`)); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := readGeneration(home); ok || err == nil || got != defaults {
		t.Fatal("settings fallback")
	}
}

func TestThinkingHint(t *testing.T) {
	history := []message{{"user", "Hello"}}
	name := "Huihui-Qwen3-14B-abliterated-v2.Q6_K.gguf"
	if thinkingHint(history, name, false)[0].Content != "Hello /no_think" || thinkingHint(history, name, true)[0].Content != "Hello /think" || history[0].Content != "Hello" || thinkingHint(history, "some-other-model", true)[0].Content != "Hello" {
		t.Fatal(history)
	}
	history[0].Content = "Hello /think"
	if thinkingHint(history, name, false)[0].Content != history[0].Content {
		t.Fatal("overrode user")
	}
}
