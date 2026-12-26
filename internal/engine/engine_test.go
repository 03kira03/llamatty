// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llamatty/internal/profile"
)

func TestDiscovery(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", home)
	t.Chdir(t.TempDir())
	exe := func(folder string) string {
		t.Helper()
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(folder, ServerName())
		if err := os.WriteFile(file, []byte("dummy"), 0700); err != nil {
			t.Fatal(err)
		}
		return file
	}
	cwd, _ := os.Getwd()
	exe(cwd)
	built := exe(filepath.Join(home, "llama.cpp", "build", "bin", "Release"))
	if got, err := findEngine("", home, bin); got != built || err != nil {
		t.Fatal(got, err)
	}
	if got, err := Select(filepath.Join(home, "llama.cpp"), home); got != built || err != nil {
		t.Fatal(got, err)
	}
	t.Chdir(t.TempDir())
	path := exe(home)
	if got, _ := findEngine("", home, bin); got != path {
		t.Fatal(got)
	}
	installed := exe(engineDir(home))
	if got, _ := findEngine("", home, bin); got != installed {
		t.Fatal(got)
	}
	adjacent := exe(bin)
	if got, _ := findEngine("", home, bin); got != adjacent {
		t.Fatal(got)
	}
	if err := profile.Store(home, "server-path", []byte(built)); err != nil {
		t.Fatal(err)
	}
	if got, _ := findEngine("", home, bin); got != built {
		t.Fatal(got)
	}
	if got, _ := findEngine(path, home, bin); got != path {
		t.Fatal(got)
	}
	if _, err := findEngine(filepath.Join(home, "absent"), home, bin); err == nil {
		t.Fatal("missing explicit path ignored")
	}
}

func TestVerifiedArchive(t *testing.T) {
	b := asset{size: 3, digest: fmt.Sprintf("%x", sha256.Sum256([]byte("abc")))}
	for _, s := range []string{"abc", "abd", "abcdef", "a"} {
		_, err := b.verified(strings.NewReader(s), func(string) {})
		if (s == "abc") != (err == nil) {
			t.Fatal(s, err)
		}
	}
	for _, entry := range []string{"build/" + ServerName(), "../" + ServerName(), "/" + ServerName(), "other"} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		f, err := z.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte("file"))
		z.Close()
		dir := t.TempDir()
		err = unpack(context.Background(), buf.Bytes(), dir, ServerName(), true)
		if strings.HasPrefix(entry, "build/") != (err == nil) {
			t.Fatal(entry, err)
		}
	}
}
