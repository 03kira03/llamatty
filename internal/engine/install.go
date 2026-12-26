// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"llamatty/internal/profile"
)

// v1.2.0's nightly-tag.txt points to b13368. Pin the asset and digest together
// so checking for a local installation needs no release API or network access.
const Build = "b13368"

type asset struct {
	suffix string
	size   int64
	digest string
}

var builds = map[string]asset{
	"darwin/arm64":  {"macos-arm64.tar.gz", 17629551, "615d610946ca893197d29d6fe4fced29db4a65aafc06c6883617902cdf8b066c"},
	"linux/arm64":   {"ubuntu-arm64.tar.gz", 19904357, "d8d87879ea308f4f3e6bfcd2ed2b913e39da20d1da890958607be6aa51494580"},
	"linux/amd64":   {"ubuntu-x64.tar.gz", 24501903, "20bc773e5520fd593df1cd7f51d9845f4b7e565296fbda940db739727358ba83"},
	"windows/arm64": {"win-cpu-arm64.zip", 15285060, "657c75770f99e64ad1be8714244af0889e68fa77cb12fc080867e497286c7598"},
	"windows/amd64": {"win-cpu-x64.zip", 27446602, "6ddc1b22f4d41c191097cb1474e6ccc64d76f006c2b178cb04c61e64cddc103f"},
}

const Platform = runtime.GOOS + "/" + runtime.GOARCH
const IntelMac = Platform == "darwin/amd64"

func (b asset) url() string {
	return "https://github.com/ggml-org/llama.cpp/releases/download/" + Build + "/llama-" + Build + "-bin-" + b.suffix
}

type report func(string)

func (b asset) download(ctx context.Context, progress report) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.url(), nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		host := r.URL.Hostname()
		if len(via) > 4 || r.URL.Scheme != "https" || (host != "github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com") {
			return errors.New("unexpected download redirect")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned %s", resp.Status)
	}
	return b.verified(resp.Body, progress)
}

func (b asset) verified(r io.Reader, progress report) ([]byte, error) {
	var buf bytes.Buffer
	src := io.LimitReader(r, b.size+1)
	for {
		_, err := io.CopyN(&buf, src, 256<<10)
		progress(fmt.Sprintf("Downloading  %d%%", int64(buf.Len())*100/b.size))
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if int64(buf.Len()) != b.size || fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())) != b.digest {
		return nil, errors.New("Size or SHA-256 mismatch. Installation stopped.")
	}
	return buf.Bytes(), nil
}

// Keep the runtime and license files together. Never use an archive path as
// an output path. Unix library symlinks become links to verified local files.
func unpack(ctx context.Context, data []byte, dir, server string, zipped bool) error {
	links := map[string]string{}
	remaining := int64(512 << 20)
	write := func(name, target string, r io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		name = strings.TrimPrefix(name, "./")
		if !fs.ValidPath(name) {
			return errors.New("unsafe archive entry")
		}
		base := path.Base(name)
		lower := strings.ToLower(base)
		if base != server && !strings.HasPrefix(lower, "lib") && !strings.HasSuffix(lower, ".dll") && !strings.HasPrefix(lower, "license") && !strings.HasSuffix(lower, ".metal") {
			return nil
		}
		if !filepath.IsLocal(base) || strings.ContainsAny(base, "\\:") {
			return errors.New("invalid file name")
		}
		if target != "" {
			target = strings.TrimPrefix(target, "./")
			if !fs.ValidPath(target) || strings.ContainsAny(target, "\\:") {
				return errors.New("unsafe library link")
			}
			links[base] = path.Base(target)
			return nil
		}
		f, err := os.OpenFile(filepath.Join(dir, base), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(r, remaining+1))
		closeErr := f.Close()
		if err != nil {
			return err
		}
		remaining -= n
		if remaining < 0 {
			return errors.New("unpacked engine exceeds 512 MiB")
		}
		return closeErr
	}
	if zipped {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		for _, f := range z.File {
			if !f.Mode().IsRegular() {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = write(f.Name, "", r)
			r.Close()
			if err != nil {
				return err
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return err
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			switch h.Typeflag {
			case tar.TypeReg, tar.TypeSymlink, tar.TypeLink:
				if err = write(h.Name, h.Linkname, tr); err != nil {
					return err
				}
			}
		}
	}
	for name, target := range links {
		for depth := 0; links[target] != ""; depth++ {
			if depth >= len(links) {
				return errors.New("cyclic library link")
			}
			target = links[target]
		}
		if err := os.Link(filepath.Join(dir, target), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	if _, err := exec.LookPath(filepath.Join(dir, server)); err != nil {
		return fmt.Errorf("archive missing %s", server)
	}
	return nil
}

func engineDir(home string) string {
	return filepath.Join(profile.Dir(home), "engine", Build+"-"+runtime.GOOS+"-"+runtime.GOARCH)
}

func Install(ctx context.Context, home string, progress report) (string, error) {
	if IntelMac {
		brew, err := exec.LookPath("brew")
		if err != nil {
			return "", errors.New("Install Homebrew first or choose a server file.")
		}
		progress("Running brew install llama.cpp")
		cmd := exec.CommandContext(ctx, brew, "install", "llama.cpp")
		cmd.Env = append(os.Environ(), "HOMEBREW_NO_ANALYTICS=1", "HOMEBREW_NO_AUTO_UPDATE=1")
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("brew install llama.cpp: %w", err)
		}
		return ServerPath("")
	}
	b, ok := builds[Platform]
	if !ok || home == "" {
		return "", errors.New("No compatible build. Select a server file.")
	}
	dest := engineDir(home)
	if _, err := os.Lstat(dest); err == nil {
		return "", errors.New("Install folder exists. Rescan or select the executable.")
	}
	progress("Connecting to GitHub")
	data, err := b.download(ctx, progress)
	if err != nil {
		return "", err
	}
	progress("SHA-256 verified. Extracting files")
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, ".install-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	name := ServerName()
	if err := unpack(ctx, data, tmp, name, strings.HasSuffix(b.suffix, ".zip")); err != nil {
		return "", err
	}
	progress("Checking llama-server")
	check, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(check, filepath.Join(tmp, name), "--version")
	Prepare(cmd)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("Cannot run llama-server: %w. Check OS dependencies.", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return filepath.Join(dest, name), nil
}

// PackageInfo describes the pinned download for this platform.
func PackageInfo() (suffix string, size int64, available bool) {
	b, ok := builds[Platform]
	return b.suffix, b.size, ok
}
