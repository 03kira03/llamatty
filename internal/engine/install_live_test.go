// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpstreamArchives(t *testing.T) {
	if os.Getenv("LLAMATTY_VERIFY_RELEASES") != "1" {
		t.Skip("opt-in network test")
	}
	ctx := context.Background()
	for target, b := range builds {
		t.Run(target, func(t *testing.T) {
			data, err := b.download(ctx, func(string) {})
			if err != nil {
				t.Fatal(err)
			}
			name := "llama-server"
			win := strings.HasPrefix(target, "windows/")
			if win {
				name += ".exe"
			}
			dir := t.TempDir()
			if err = unpack(ctx, data, dir, name, win); err != nil {
				t.Fatal(err)
			}
			if target == Platform {
				out, err := exec.Command(filepath.Join(dir, name), "--help").CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %.500s", err, out)
				}
				for _, flag := range []string{"--no-agent", "--no-webui", "--cors-origins", "--offline", "--reasoning"} {
					if !strings.Contains(string(out), flag) {
						t.Error(flag)
					}
				}
			}
		})
	}
}
