// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"context"
	"fmt"
	"strings"

	"llamatty/internal/attachment"

	"github.com/gdamore/tcell/v2"
)

var commands = [][2]string{
	{"/regen", "Regenerate the last reply"},
	{"/clear", "Clear this chat"},
	{"/read ", "Attach a UTF-8 text file"},
	{"/glob ", "Attach files by pattern"},
	{"/attach ", "Attach an image, audio file or video"},
	{"/history", "Jump to the first message"},
	{"/back", "Return to the menu"},
	{"/exit", "Leave chat"},
}

func (a *app) chatKey(k *tcell.EventKey) {
	key := k.Key()
	popup := a.input.text() == "/"
	switch key {
	case tcell.KeyEsc:
		if a.cancel != nil {
			a.cancel()
		} else if len(a.input.value) > 0 {
			a.input.clear()
		} else {
			a.back()
		}
		return
	case tcell.KeyUp, tcell.KeyDown:
		delta := 1
		if key == tcell.KeyUp {
			delta = -1
		}
		if popup {
			a.slashIndex = (a.slashIndex + delta + len(commands)) % len(commands)
		} else {
			a.move(delta)
		}
		return
	case tcell.KeyPgDn, tcell.KeyPgUp:
		a.pageKey(key)
		return
	case tcell.KeyHome, tcell.KeyEnd:
		if len(a.input.value) == 0 {
			a.pageKey(key)
			return
		}
	case tcell.KeyCtrlJ:
		a.input.insert('\n')
		return
	case tcell.KeyEnter:
		if k.Modifiers()&(tcell.ModShift|tcell.ModAlt) != 0 || shiftPressed() {
			a.input.insert('\n')
			return
		}
		if a.cancel != nil {
			return
		}
		if popup {
			cmd := commands[a.slashIndex][0]
			a.input.set(cmd)
			if strings.HasSuffix(cmd, " ") {
				return
			}
		}
		a.submit()
		return
	}
	a.input.key(k)
	if a.input.text() == "/" {
		a.slashIndex = 0
	}
}

func (a *app) submit() {
	text := strings.TrimSpace(a.input.text())
	if text == "" {
		return
	}
	a.input.clear()
	a.notice = ""
	switch text {
	case "/exit", "/back":
		a.back()
		return
	case "/clear":
		a.messages = nil
		a.media = nil
		a.pendingMedia = nil
		a.mediaBytes = 0
		a.scroll = 0
		a.attachment = ""
		a.attached = 0
		a.notice = "Chat cleared."
		return
	case "/history":
		a.scroll = a.distance
		return
	case "/regen":
		if len(a.messages) < 2 {
			a.notice = "Nothing to regenerate."
			return
		}
		a.messages = a.messages[:len(a.messages)-1]
	default:
		cmd, path, _ := strings.Cut(text, " ")
		if cmd == "/attach" {
			if a.cfg.runtime.Mode == "embeddings" || a.cfg.runtime.Mode == "rerank" {
				a.notice = "Media requires a chat model."
				return
			}
			part, n, err := attachment.ReadMedia(path, attachment.MediaLimit-a.mediaBytes)
			if err != nil {
				a.notice = err.Error()
				return
			}
			a.mediaBytes += n
			a.pendingMedia = append(a.pendingMedia, part)
			a.notice = "Attached " + part.Name + ". Write a message to send."
			return
		}
		if cmd == "/read" || cmd == "/glob" {
			content, count, err := attachment.ReadText(path, cmd == "/glob", attachment.TextLimit-len(a.attachment))
			if err != nil {
				a.notice = err.Error()
				return
			}
			a.attachment += content
			a.attached += count
			a.notice = fmt.Sprintf("Attached %d file(s). Write a message to send.", a.attached)
			return
		}
		if len(a.pendingMedia) > 0 {
			if a.media == nil {
				a.media = map[int][]attachment.Media{}
			}
			a.media[len(a.messages)] = a.pendingMedia
			a.pendingMedia = nil
		}
		a.messages = append(a.messages, message{"user", a.attachment + text})
		a.attachment = ""
		a.attached = 0
	}
	a.scroll = 0
	a.messages = append(a.messages, message{"assistant", ""})
	history := a.messages[:len(a.messages)-1]
	if a.cfg.runtime.Mode == "chat" || a.cfg.runtime.Mode == "router" {
		history = thinkingHint(history, a.modelName(), a.generation.Thinking)
	}
	var params *generation
	if a.tuned {
		snapshot := a.generation
		params = &snapshot
	}
	var used int
	backend := a.server
	opt := requestOptions{mode: a.cfg.runtime.Mode, tools: a.cfg.runtime.Tools, parts: a.media, model: a.apiModel, usage: &used}
	if opt.model == "" && len(a.state.models) > 0 {
		opt.model = a.state.models[0]
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	out := make(chan token, 64)
	a.stream = out
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		defer close(out)
		speed, err := backend.stream(ctx, history, params, func(delta string) {
			select {
			case out <- token{text: delta}:
			case <-ctx.Done():
			}
		}, opt)
		if ctx.Err() != nil {
			err = context.Canceled
		}
		select {
		case out <- token{done: true, speed: speed, used: used, err: err}:
		case <-ctx.Done():
		}
	}()
}

func (a *app) receive(t token) {
	last := &a.messages[len(a.messages)-1]
	if !t.done {
		last.Content += t.text
		return
	}
	a.cancel()
	a.cancel = nil
	a.stream = nil
	// Some Qwen chat templates prepend an empty block even with reasoning off.
	if body, ok := strings.CutPrefix(last.Content, "<think>"); ok {
		if prefix, reply, found := strings.Cut(body, "</think>"); found && strings.TrimSpace(prefix) == "" {
			last.Content = strings.TrimLeft(reply, "\r\n")
		}
	}
	switch {
	case t.err == context.Canceled:
		a.notice = "Generation stopped."
	case t.err != nil:
		a.notice = t.err.Error()
	case last.Content == "":
		a.notice = "Empty response. Try /regen."
	case t.speed > 0:
		a.notice = fmt.Sprintf("%.1f tokens/s", t.speed)
	default:
		a.notice = "Ready"
	}
	if t.err == nil && t.used > 0 {
		if a.state.external || a.cfg.runtime.Mode != "chat" {
			a.notice += fmt.Sprintf("   /   %d tokens", t.used)
		} else {
			a.notice += fmt.Sprintf("   /   Context %d of %d", t.used, a.cfg.contextSize)
		}
	}
}

// This GGUF ships a plain ChatML template which ignores enable_thinking.
// Apply Qwen's soft switch only to the outgoing copy of the last turn.
func thinkingHint(history []message, model string, on bool) []message {
	model = strings.ToLower(model)
	if len(history) == 0 || !strings.Contains(model, "huihui") || !strings.Contains(model, "qwen3-14b") {
		return history
	}
	last := len(history) - 1
	text := history[last].Content
	if history[last].Role != "user" || strings.HasSuffix(text, "/think") || strings.HasSuffix(text, "/no_think") {
		return history
	}
	copyOfHistory := append([]message(nil), history...)
	suffix := " /no_think"
	if on {
		suffix = " /think"
	}
	copyOfHistory[last].Content += suffix
	return copyOfHistory
}
