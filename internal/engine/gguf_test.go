// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"llamatty/internal/testgguf"
)

func TestInspectGGUF(t *testing.T) {
	p := filepath.Join(t.TempDir(), "misleading-name-Q6_K.gguf")
	check := func(data []byte) (GGUFInfo, error) {
		t.Helper()
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		return InspectGGUF(p)
	}
	file := testgguf.File("qwen3", 0, 1)
	for _, v := range []byte{2, 3} {
		file[4] = v
		m, err := check(file)
		if err != nil || m.Version != uint64(v) || m.Arch != "qwen3" || m.Context != 8192 || m.Quant != "F32" || m.Parameters != 2 || !m.ChatTemplate || m.Bytes != uint64(len(file)) {
			t.Fatal(m, err)
		}
	}
	m, err := check(testgguf.File("future_arch", 0, 1))
	if err != nil || m.Arch != "future_arch" {
		t.Fatal(m, err)
	}
	bad := map[string][]byte{
		"empty": nil, "magic": []byte("bad file"), "version": append([]byte("GGUF"), 4, 0, 0, 0),
		"short header": file[:21], "short metadata": file[:135], "short weights": file[:len(file)-1],
		"projector": testgguf.File("clip", 0, 1), "missing arch": testgguf.File("", 0, 1),
	}
	bad["adapter"] = bytes.Replace(file, append([]byte{5, 0, 0, 0, 0, 0, 0, 0}, []byte("model")...), append([]byte{7, 0, 0, 0, 0, 0, 0, 0}, []byte("adapter")...), 1)
	for _, offset := range []int{8, 16, 24, bytes.Index(file, []byte("tokenizer.ggml.tokens")) + len("tokenizer.ggml.tokens") + 8, bytes.Index(file, []byte("weight")) + 10} {
		b := bytes.Clone(file)
		binary.LittleEndian.PutUint64(b[offset:], math.MaxUint64)
		if _, err := check(b); err == nil {
			t.Errorf("accepted oversized value at %d", offset)
		}
	}
	for name, data := range bad {
		if _, err := check(data); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestStandaloneZeroSplitCount(t *testing.T) {
	dir := t.TempDir()
	data := testgguf.File("qwen2", 0, 0)
	path := putModelFile(t, filepath.Join(dir, "coder.gguf"), data)
	info, err := InspectGGUF(path)
	if err != nil || info.Parts != 1 || info.Parameters != 2 {
		t.Fatalf("standalone GGUF with split.count=0: %+v, %v", info, err)
	}
	model, release, err := PrepareGGUF(path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if model != path {
		t.Fatalf("expected the original file, got %s", model)
	}

	incomplete := bytes.Clone(data)
	const key = "split.tensors.count"
	offset := bytes.Index(incomplete, []byte(key)) + len(key) + 4
	binary.LittleEndian.PutUint32(incomplete[offset:], 2)
	undeclared := bytes.Replace(data, []byte(key), []byte("other.tensors.count"), 1)
	for name, content := range map[string][]byte{
		"missing-tensors.gguf":      incomplete,
		"undeclared-total.gguf":     undeclared,
		"wrong-index.gguf":          testgguf.File("qwen2", 1, 0),
		"coder-00001-of-00002.gguf": data,
		"truncated.gguf":            data[:len(data)-1],
	} {
		if _, err := InspectGGUF(putModelFile(t, filepath.Join(dir, name), content)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestInspectSplitGGUF(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "model-00001-of-00002.gguf")
	last := filepath.Join(dir, "model-00002-of-00002.gguf")
	write := func(path, arch string, n uint16) {
		t.Helper()
		if err := os.WriteFile(path, testgguf.File(arch, n, 2), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(first, "llama", 0)
	if _, err := InspectGGUF(first); err == nil {
		t.Fatal("accepted missing part")
	}
	write(last, "gemma3", 1)
	if _, err := InspectGGUF(first); err == nil {
		t.Fatal("accepted different architectures")
	}
	write(last, "llama", 1)
	if _, err := InspectGGUF(last); err == nil {
		t.Fatal("accepted second part")
	}
	m, err := InspectGGUF(first)
	if err != nil || m.Parts != 2 || m.Parameters != 4 || m.Bytes != 2*uint64(len(testgguf.File("llama", 0, 2))) {
		t.Fatal(m, err)
	}
}

func TestSplitExtensionCase(t *testing.T) {
	for _, ext := range []string{".GGUF", ".GgUf"} {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			first := putModelFile(t, filepath.Join(dir, "model-00001-of-00002"+ext), testgguf.File("llama", 0, 2))
			last := putModelFile(t, filepath.Join(dir, "model-00002-of-00002"+ext), testgguf.File("llama", 1, 2))
			if info, err := InspectGGUF(first); err != nil || info.Parts != 2 || info.Parameters != 4 {
				t.Fatal(info, err)
			}
			path, cleanup, err := PrepareGGUF(first)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if filepath.Ext(path) != ".gguf" {
				t.Fatal("llama.cpp needs a lowercase extension", path)
			}
			info, err := InspectGGUF(path)
			if err != nil || info.Parts != 2 || info.Parameters != 4 {
				t.Fatal(info, err)
			}
			// Exercise the link fallback even on case-insensitive filesystems.
			link, remove, err := linkShards([]string{first, last}, ext)
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			if _, err := InspectGGUF(link); err != nil {
				t.Fatal(err)
			}
			orig, err := os.Stat(first)
			if err != nil {
				t.Fatal(err)
			}
			target, err := os.Stat(link)
			if err != nil || !os.SameFile(orig, target) {
				t.Fatal("shard was copied", err)
			}
			remove()
			if _, err := os.Stat(filepath.Dir(link)); !os.IsNotExist(err) {
				t.Fatal("link folder not removed", err)
			}
			if _, err := InspectGGUF(first); err != nil {
				t.Fatal("original damaged", err)
			}
		})
	}
}
