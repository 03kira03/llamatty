// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llamatty/internal/testgguf"
)

func putModelFile(t *testing.T, path string, b []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRecursiveModels(t *testing.T) {
	d := t.TempDir()
	write := func(name string) string { return putModelFile(t, filepath.Join(d, name), []byte("test")) }
	a := write("a/nested/weights.GGUF")
	b := write("b/weights.GGUF")
	c := write("parts/q-00001-of-00002.gguf")
	for _, name := range []string{"parts/q-00002-of-00002.gguf", "a/mmproj-q.gguf", "a/ggml-vocab-test.gguf", "a/model.gguf.incomplete", "b/model.safetensors"} {
		write(name)
	}
	if err := os.Link(a, filepath.Join(d, "b", "other.gguf")); err != nil {
		t.Log(err)
	}
	roots := []ModelRoot{{Path: filepath.Join(d, "absent"), Source: "Folder"}, {Path: d}, {Path: filepath.Dir(a)}, {Path: d}}
	got := Discover(t.Context(), roots)
	if len(got.Models) != 3 || got.Warning == "" {
		t.Fatal(got)
	}
	for i, want := range []string{a, b, c} {
		if got.Models[i].Path != want {
			t.Fatal(got.Models)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Discover(ctx, roots); len(got.Models) != 0 {
		t.Fatal(got)
	}
}

func TestSnapshotsAndLinks(t *testing.T) {
	d := t.TempDir()
	cache := filepath.Join(d, "hub", "models--org--model")
	blob := putModelFile(t, filepath.Join(cache, "blobs", "deadbeef"), testgguf.File("llama", 0, 1))
	first := filepath.Join(cache, "snapshots", "abc", "model.gguf")
	for _, rev := range []string{"abc", "def"} {
		dir := filepath.Join(cache, "snapshots", rev)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join("..", "..", "blobs", "deadbeef"), filepath.Join(dir, "model.gguf")); err != nil {
			t.Skip(err)
		}
	}
	if err := os.Symlink(d, filepath.Join(cache, "loop")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(blob+"missing", filepath.Join(cache, "broken.gguf")); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(cache, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HF_HUB_CACHE", filepath.Join(d, "hub"))
	t.Setenv("OLLAMA_MODELS", t.TempDir())
	roots := append(AutoRoots(t.TempDir()), ModelRoot{Path: alias})
	got := Discover(t.Context(), roots)
	if len(got.Models) != 1 || got.Models[0].Source != "Hugging Face" || got.Models[0].Path != first {
		t.Fatal(got)
	}
	if _, err := InspectGGUF(first); err != nil {
		t.Fatal(err)
	}
	got = Discover(t.Context(), []ModelRoot{{Path: alias}})
	if len(got.Models) != 1 || !strings.HasPrefix(got.Models[0].Path, alias) {
		t.Fatal(got)
	}
}

func TestModelLocations(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HF_HUB_CACHE", "HUGGINGFACE_HUB_CACHE", "HF_HOME", "XDG_CACHE_HOME", "OLLAMA_MODELS"} {
		t.Setenv(key, "")
	}
	for _, dir := range []string{".lmstudio/models/user/a", ".cache/lm-studio/models/user/b", ".cache/huggingface/hub/models--owner--name/snapshots/main"} {
		putModelFile(t, filepath.Join(home, dir, "demo.gguf"), []byte("test"))
	}
	roots := AutoRoots(home)
	if roots[0].Path != filepath.Join(home, ".ollama", "models") {
		t.Fatal(roots)
	}
	t.Setenv("OLLAMA_MODELS", filepath.Join(home, "ollama"))
	if got := Discover(t.Context(), AutoRoots(home)); len(got.Models) != 3 {
		t.Fatal(got)
	}
	for _, pair := range [][2]string{{"XDG_CACHE_HOME", "huggingface/hub"}, {"HF_HOME", "hub"}, {"HUGGINGFACE_HUB_CACHE", ""}, {"HF_HUB_CACHE", ""}} {
		dir := t.TempDir()
		t.Setenv(pair[0], dir)
		roots = AutoRoots(home)
		if roots[0].Path != filepath.Join(home, "ollama") || roots[len(roots)-1].Path != filepath.Join(dir, pair[1]) {
			t.Fatal(roots)
		}
	}
}

func TestOllamaModelLayers(t *testing.T) {
	d := t.TempDir()
	blob := func(id string, b []byte) string {
		return putModelFile(t, filepath.Join(d, "blobs", "sha256-"+strings.Repeat(id, 64)), b)
	}
	valid := blob("a", testgguf.File("llama", 0, 1))
	blob("b", []byte("not GGUF"))
	blob("c", testgguf.File("llama", 0, 1))
	putModelFile(t, filepath.Join(d, "private.gguf.other"), testgguf.File("llama", 0, 1))
	layer := func(kind, digest string) string {
		return fmt.Sprintf(`{"mediaType":"application/vnd.ollama.image.%s","digest":"%s"}`, kind, digest)
	}
	manifest := func(name, content string) {
		putModelFile(t, filepath.Join(d, "manifests", "registry.ollama.ai", "owner", "name", name), []byte(content))
	}
	doc := `{"layers":[` + strings.Join([]string{
		layer("model", "sha256:"+strings.Repeat("a", 64)), layer("model", "sha256:"+strings.Repeat("b", 64)),
		layer("model", "sha256:"+strings.Repeat("f", 64)), layer("projector", "sha256:"+strings.Repeat("c", 64)),
		layer("model", "../private.gguf.other"),
	}, ",") + "]}"
	blob("d", []byte(doc))
	manifest("bad", "{")
	manifest("latest", `{"manifests":[{"digest":"sha256:`+strings.Repeat("d", 64)+`"}]}`)
	manifest("stable", doc)
	got := Discover(t.Context(), []ModelRoot{{Path: d}})
	if len(got.Models) != 1 || got.Models[0].Path != valid || got.Models[0].Name != "owner/name:latest" {
		t.Fatal(got)
	}
	if _, err := InspectGGUF(valid); err != nil {
		t.Fatal(err)
	}
	if _, err := ModelPath(filepath.Join(d, "private.gguf.other")); err == nil {
		t.Fatal("arbitrary extension accepted")
	}
	if blobPath(d, "sha256:../x") != "" {
		t.Fatal("invalid digest accepted")
	}
}
