// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

type editor struct {
	value  []rune
	cursor int
	fresh  bool
}

func (e *editor) set(text string) {
	e.fresh = false
	e.value = []rune(text)
	e.cursor = len(e.value)
}
func (e *editor) selectValue(s string) { e.set(s); e.fresh = true }
func (e *editor) clear()               { *e = editor{} }
func (e *editor) text() string         { return string(e.value) }

func (e *editor) insert(r rune) {
	if r != '\n' && r != '\t' && unicode.IsControl(r) {
		return
	}
	if e.fresh {
		e.clear()
	}
	if len(e.value) >= 65536 {
		return
	}
	e.value = append(e.value, 0)
	copy(e.value[e.cursor+1:], e.value[e.cursor:])
	e.value[e.cursor] = r
	e.cursor++
}

func (e *editor) key(k *tcell.EventKey) {
	if k.Key() != tcell.KeyRune {
		e.fresh = false
	}
	switch k.Key() {
	case tcell.KeyLeft:
		if e.cursor > 0 {
			e.cursor--
		}
	case tcell.KeyRight:
		if e.cursor < len(e.value) {
			e.cursor++
		}
	case tcell.KeyHome:
		e.cursor = 0
	case tcell.KeyEnd:
		e.cursor = len(e.value)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if e.cursor > 0 {
			e.cursor--
			e.value = append(e.value[:e.cursor], e.value[e.cursor+1:]...)
		}
	case tcell.KeyDelete:
		if e.cursor < len(e.value) {
			e.value = append(e.value[:e.cursor], e.value[e.cursor+1:]...)
		}
	case tcell.KeyRune:
		e.insert(k.Rune())
	}
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func cells(s string) int { return uniseg.StringWidth(s) }

func clip(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = strings.NewReplacer("\n", " ", "\t", " ").Replace(clean(s))
	if cells(s) <= width {
		return s
	}
	it := uniseg.NewGraphemes(s)
	n := 0
	for it.Next() {
		width -= it.Width()
		if width < 1 {
			break
		}
		_, n = it.Positions()
	}
	return s[:n] + "…"
}

func wrap(s string, width int) []string {
	var rows []string
	var buf strings.Builder
	used := 0
	it := uniseg.NewGraphemes(strings.ReplaceAll(clean(s), "\t", "    "))
	for it.Next() {
		if it.Str() == "\n" || used+it.Width() > width {
			rows = append(rows, buf.String())
			buf.Reset()
			used = 0
			if it.Str() == "\n" {
				continue
			}
		}
		buf.WriteString(it.Str())
		used += it.Width()
	}
	return append(rows, buf.String())
}
