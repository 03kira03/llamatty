// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package profile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Dir reuses an existing legacy profile, including its large GGUF files.
// A new profile always wins if the user keeps both directories.
func Dir(home string) string {
	dir := filepath.Join(home, ".llamatty")
	if home != "" {
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			old := filepath.Join(home, ".llama-tui")
			if info, err := os.Stat(old); err == nil && info.IsDir() {
				return old
			}
		}
	}
	return dir
}

func Label(home string) string { return "~/" + filepath.Base(Dir(home)) }

func Env(key string) string {
	if value, set := os.LookupEnv("LLAMATTY_" + key); set {
		return value
	}
	return os.Getenv("LLAMA_TUI_" + key)
}

// Lock serializes read-modify-write operations across processes. Store replaces
// the data file, so keep the lock on a separate, stable file. Close to release.
func Lock(home, file string) (*os.File, error) {
	if home == "" {
		return nil, errors.New("Home directory unavailable")
	}
	dir := Dir(home)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, file+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("Cannot lock %s. Retry: %w", file, err)
	}
	return f, nil
}

func Store(home, file string, data []byte) error {
	if home == "" {
		return errors.New("Home directory unavailable")
	}
	dir := Dir(home)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".pref-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, file))
}
