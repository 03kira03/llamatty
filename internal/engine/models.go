// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func ModelPath(path string) (string, error) {
	path = strings.Trim(strings.TrimSpace(path), "\"")
	if strings.HasPrefix(path, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(h, path[2:])
		}
	}
	p, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(p), ".gguf") {
		return "", errors.New("select a regular .gguf file")
	}
	return p, nil
}

func Models(dir string) ([]string, error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, f := range files {
		n := strings.ToLower(f.Name())
		if f.IsDir() || !strings.HasSuffix(n, ".gguf") || strings.HasPrefix(n, "ggml-vocab-") || strings.HasPrefix(n, "mmproj") {
			continue
		}
		if p, err := ModelPath(filepath.Join(dir, f.Name())); err == nil {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths, nil
}
