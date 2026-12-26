// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

type Model struct {
	Path, Name, Source string
}

type ModelRoot struct {
	Path, Source string
}

// Directories are searched in priority order. Never scan an empty path (cwd).
func AutoRoots(home string) []ModelRoot {
	var roots []ModelRoot
	add := func(path, source string) {
		if path != "" {
			roots = append(roots, ModelRoot{path, source})
		}
	}
	if dir := os.Getenv("OLLAMA_MODELS"); dir != "" {
		add(dir, "Ollama")
	} else {
		if home != "" {
			add(filepath.Join(home, ".ollama", "models"), "Ollama")
		}
		if runtime.GOOS == "linux" {
			add("/usr/share/ollama/.ollama/models", "Ollama")
		}
	}
	if home != "" {
		add(filepath.Join(home, ".lmstudio", "models"), "LM Studio")
		add(filepath.Join(home, ".cache", "lm-studio", "models"), "LM Studio")
	}
	hub := os.Getenv("HF_HUB_CACHE")
	if hub == "" {
		hub = os.Getenv("HUGGINGFACE_HUB_CACHE")
	}
	if hub == "" {
		hf := os.Getenv("HF_HOME")
		if hf == "" {
			cache := os.Getenv("XDG_CACHE_HOME")
			if cache == "" && home != "" {
				cache = filepath.Join(home, ".cache")
			}
			if cache != "" {
				hf = filepath.Join(cache, "huggingface")
			}
		}
		if hf != "" {
			hub = filepath.Join(hf, "hub")
		}
	}
	add(hub, "Hugging Face")
	return roots
}

func LocalPath(path string) (string, error) {
	path = strings.Trim(strings.TrimSpace(path), "\"")
	if path == "" {
		return "", errors.New("enter a path")
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(h, path[2:])
	}
	return filepath.Abs(path)
}

func ModelPath(path string) (string, error) {
	p, err := LocalPath(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || !(strings.EqualFold(filepath.Ext(p), ".gguf") || isOllamaGGUF(p)) {
		return "", errors.New("select a regular .gguf file or an Ollama GGUF blob")
	}
	return p, nil
}

var shardName = regexp.MustCompile(`(?i)-([0-9]{5})-of-[0-9]{5}\.gguf$`)

func candidate(name string) bool {
	n := strings.ToLower(name)
	if !strings.HasSuffix(n, ".gguf") || strings.HasPrefix(n, "ggml-vocab-") || strings.HasPrefix(n, "mmproj") {
		return false
	}
	match := shardName.FindStringSubmatch(n)
	return match == nil || match[1] == "00001"
}

type Catalog struct {
	Models  []Model
	Warning string
}

// A shared first shard does not imply shared siblings. Keep each split
// path selectable, even when two snapshots link to the same blob.
func SameModel(path, other string, info, otherInfo os.FileInfo) bool {
	return path == other || (os.SameFile(info, otherInfo) &&
		!shardName.MatchString(path) && !shardName.MatchString(other))
}

type seenModel struct {
	path string
	info os.FileInfo
}

type scanner struct {
	Catalog
	ctx  context.Context
	seen map[int64][]seenModel
}

// Dedupe file identities, not names or contents. Keep the path with the
// original extension and sibling shards (especially HF snapshot symlinks).
func (s *scanner) add(m Model) {
	info, err := os.Stat(m.Path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	size := info.Size()
	for _, other := range s.seen[size] {
		if SameModel(m.Path, other.path, info, other.info) {
			return
		}
	}
	s.seen[size] = append(s.seen[size], seenModel{m.Path, info})
	s.Models = append(s.Models, m)
}

func (s *scanner) warn(err error) {
	if s.Warning == "" {
		s.Warning = err.Error()
	}
}

// WalkDir ignores directory symlinks. Resolve only explicitly chosen roots,
// so a linked library works without following cycles inside it.
func Discover(ctx context.Context, roots []ModelRoot) Catalog {
	s := scanner{ctx: ctx, seen: make(map[int64][]seenModel)}
	var visited []string
	for _, root := range roots {
		if ctx.Err() != nil {
			break
		}
		dir, err := LocalPath(root.Path)
		if err != nil {
			s.warn(err)
			continue
		}
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) || root.Source == "Folder" {
				s.warn(err)
			}
			continue
		}
		covered := false
		for _, previous := range visited {
			if rel, err := filepath.Rel(previous, real); err == nil && filepath.IsLocal(rel) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		visited = append(visited, real)
		err = filepath.WalkDir(real, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				s.warn(err)
				return nil
			}
			if d.IsDir() {
				if d.Name() == "manifests" {
					store := filepath.Dir(path)
					if blobs, e := os.Stat(filepath.Join(store, "blobs")); e == nil && blobs.IsDir() {
						rel, _ := filepath.Rel(real, store)
						s.ollama(filepath.Join(dir, rel))
						return filepath.SkipDir
					}
				}
				return nil
			}
			if path == real {
				return fmt.Errorf("Not a folder: %s", dir)
			}
			if candidate(d.Name()) {
				// Preserve the configured spelling of a symlinked root.
				rel, _ := filepath.Rel(real, path)
				s.add(Model{Path: filepath.Join(dir, rel), Name: d.Name(), Source: root.Source})
			}
			return nil
		})
		if err != nil && ctx.Err() == nil {
			s.warn(err)
		}
	}
	return s.Catalog
}
