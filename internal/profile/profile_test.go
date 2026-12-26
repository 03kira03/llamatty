// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyProfile(t *testing.T) {
	home := t.TempDir()
	current := filepath.Join(home, ".llamatty")
	old := filepath.Join(home, ".llama-tui")
	if Dir(home) != current {
		t.Fatal("unexpected default path")
	}
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	if Dir(home) != old || Label(home) != "~/.llama-tui" {
		t.Fatal("existing profile missing")
	}
	if err := Store(home, "server.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(old, "server.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(current, 0700); err != nil {
		t.Fatal(err)
	}
	if Dir(home) != current || Label(home) != "~/.llamatty" {
		t.Fatal("new profile should win")
	}
}
func TestEnvironmentPrecedence(t *testing.T) {
	t.Setenv("LLAMA_TUI_EXAMPLE", "legacy")
	if Env("EXAMPLE") != "legacy" {
		t.Fatal("legacy environment missing")
	}
	t.Setenv("LLAMATTY_EXAMPLE", "current")
	if Env("EXAMPLE") != "current" {
		t.Fatal("new environment should win")
	}
	t.Setenv("LLAMATTY_EXAMPLE", "")
	if Env("EXAMPLE") != "" {
		t.Fatal("disabled value fell back to old environment")
	}
}

func TestLockAcrossReplacement(t *testing.T) {
	home := t.TempDir()
	const file = "folders.json"
	first, err := Lock(home, file)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := Store(home, file, []byte("[]")); err != nil {
		t.Fatal(err)
	}
	if other, err := Lock(home, file); err == nil {
		other.Close()
		t.Fatal("two sessions held the lock")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := Lock(home, file)
	if err != nil {
		t.Fatal(err)
	}
	next.Close()
}
