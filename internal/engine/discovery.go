// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"llamatty/internal/profile"
)

func ServerName() string {
	if runtime.GOOS == "windows" {
		return "llama-server.exe"
	}
	return "llama-server"
}

// Search installation locations only. A binary in an arbitrary working
// directory must never shadow the user's installation.
func ServerPath(explicit string) (string, error) {
	home, _ := os.UserHomeDir()
	self, _ := os.Executable()
	return findEngine(explicit, home, filepath.Dir(self))
}

func findEngine(explicit, home, bin string) (string, error) {
	if explicit != "" {
		if filepath.Base(explicit) != explicit {
			var err error
			explicit, err = filepath.Abs(explicit)
			if err != nil {
				return "", err
			}
		}
		return exec.LookPath(explicit)
	}
	name := ServerName()
	var candidates []string
	if home != "" {
		if saved, err := os.ReadFile(filepath.Join(profile.Dir(home), "server-path")); err == nil && filepath.IsAbs(string(saved)) {
			candidates = append(candidates, string(saved))
		}
	}
	if filepath.IsAbs(bin) {
		candidates = append(candidates, filepath.Join(bin, name))
	}
	if home != "" {
		candidates = append(candidates, filepath.Join(engineDir(home), name))
	}
	candidates = append(candidates, name)
	if home != "" {
		candidates = append(candidates, filepath.Join(home, ".local", "bin", name))
	}
	for _, root := range []string{home, bin, filepath.Dir(bin)} {
		if !filepath.IsAbs(root) {
			continue
		}
		for _, rel := range []string{"build/bin", "build/bin/Release", "bin", "."} {
			candidates = append(candidates, filepath.Join(root, "llama.cpp", rel, name))
		}
	}
	switch runtime.GOOS {
	case "darwin", "linux":
		for _, d := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"} {
			candidates = append(candidates, filepath.Join(d, name))
		}
	case "windows":
		for _, d := range []string{os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
			if filepath.IsAbs(d) {
				candidates = append(candidates, filepath.Join(d, "llama.cpp", name), filepath.Join(d, "Microsoft", "WinGet", "Links", name))
			}
		}
	}
	for _, candidate := range candidates {
		if p, err := exec.LookPath(candidate); err == nil && filepath.IsAbs(p) {
			return p, nil
		}
	}
	return "", errors.New("llama-server not found. Open Engine setup (9).")
}

func Select(input, home string) (string, error) {
	p := strings.Trim(strings.TrimSpace(input), "\"")
	if strings.HasPrefix(p, "~/") && home != "" {
		p = filepath.Join(home, p[2:])
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("Enter an absolute path to " + ServerName())
	}
	if f, err := os.Stat(p); err == nil && f.IsDir() {
		for _, sub := range []string{".", "build/bin", "build/bin/Release", "bin"} {
			if exe, err := exec.LookPath(filepath.Join(p, sub, ServerName())); err == nil {
				return exe, nil
			}
		}
		return "", errors.New("No llama-server here. Choose a binary or a built folder.")
	}
	return exec.LookPath(p)
}
