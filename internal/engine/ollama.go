// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var blobName = regexp.MustCompile(`^sha256-[a-fA-F0-9]{64}$`)

func isOllamaGGUF(path string) bool {
	if filepath.Base(filepath.Dir(path)) != "blobs" || !blobName.MatchString(filepath.Base(path)) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [4]byte
	_, err = io.ReadFull(f, magic[:])
	return err == nil && string(magic[:]) == "GGUF"
}

type ollamaLayer struct {
	MediaType string
	Digest    string
}

// No paths from manifest JSON are trusted. Resolve only SHA-256 identifiers
// inside this store. Treat templates, projectors and other layers as metadata.
func blobPath(store, digest string) string {
	name := strings.Replace(digest, ":", "-", 1)
	if !blobName.MatchString(name) {
		return ""
	}
	return filepath.Join(store, "blobs", name)
}

func (s *scanner) manifest(store, path, name string, depth int) {
	const limit = 1 << 20
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	f.Close()
	var doc struct{ Layers, Manifests []ollamaLayer }
	if err != nil || len(data) > limit || json.Unmarshal(data, &doc) != nil {
		return
	}
	for _, l := range doc.Layers {
		if s.ctx.Err() != nil {
			return
		}
		if l.MediaType != "application/vnd.ollama.image.model" {
			continue
		}
		blob := blobPath(store, l.Digest)
		if st, err := os.Stat(blob); err == nil && st.Mode().IsRegular() && isOllamaGGUF(blob) {
			s.add(Model{Path: blob, Name: name, Source: "Ollama"})
		}
	}
	// Some tags point to a list of alternative manifests.
	if depth == 0 {
		for _, child := range doc.Manifests {
			if s.ctx.Err() != nil {
				return
			}
			if p := blobPath(store, child.Digest); p != "" {
				s.manifest(store, p, name, depth+1)
			}
		}
	}
}

func (s *scanner) ollama(store string) {
	root := filepath.Join(store, "manifests")
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		if err != nil {
			s.warn(err)
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		repo, tag := filepath.Split(rel)
		if repo == "" {
			return nil
		}
		repo = strings.TrimSuffix(filepath.ToSlash(repo), "/")
		repo = strings.TrimPrefix(repo, "registry.ollama.ai/")
		repo = strings.TrimPrefix(repo, "library/")
		s.manifest(store, path, repo+":"+tag, 0)
		return nil
	})
}
