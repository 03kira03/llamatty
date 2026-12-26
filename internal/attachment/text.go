// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package attachment

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const TextLimit = 64 << 10

func ReadText(pattern string, glob bool, remaining int) (string, int, error) {
	pattern = strings.Trim(strings.TrimSpace(pattern), "\"")
	if pattern == "" {
		return "", 0, errors.New("enter a file name or pattern")
	}
	paths := []string{pattern}
	if glob {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return "", 0, err
		}
		paths = matches
	}
	if len(paths) == 0 || len(paths) > 16 {
		return "", 0, errors.New("select 1 to 16 files")
	}
	var buf strings.Builder
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return "", 0, err
		}
		if !info.Mode().IsRegular() {
			return "", 0, fmt.Errorf("%s is not a regular file", p)
		}
		f, err := os.Open(p)
		if err != nil {
			return "", 0, err
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(remaining)+1))
		f.Close()
		if err != nil {
			return "", 0, err
		}
		if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
			return "", 0, errors.New("only UTF-8 text files are supported")
		}
		fmt.Fprintf(&buf, "File: %s\n%s\n\n", filepath.Base(p), data)
		if buf.Len() > remaining {
			return "", 0, errors.New("attachments exceed 64 KiB")
		}
	}
	return buf.String(), len(paths), nil
}
