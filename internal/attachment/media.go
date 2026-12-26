// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package attachment

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const MediaLimit = 16 << 20

type Media struct {
	Kind string
	URL  string
	Name string
}

func ReadMedia(path string, remaining int) (Media, int, error) {
	path = strings.Trim(strings.TrimSpace(path), "\"")
	if strings.HasPrefix(path, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(h, path[2:])
		}
	}
	mime := map[string]string{
		".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp",
		".wav": "audio/wav", ".mp3": "audio/mpeg", ".flac": "audio/flac", ".ogg": "audio/ogg",
		".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	}[strings.ToLower(filepath.Ext(path))]
	if mime == "" {
		return Media{}, 0, errors.New("Use a local image, audio file or video.")
	}
	info, err := os.Stat(path)
	if err != nil {
		return Media{}, 0, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > int64(remaining) {
		return Media{}, 0, errors.New("Use a nonempty file. Media limit is 16 MiB per chat.")
	}
	f, err := os.Open(path)
	if err != nil {
		return Media{}, 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(remaining+1)))
	if err != nil {
		return Media{}, 0, err
	}
	if len(data) > remaining {
		return Media{}, 0, errors.New("Media limit is 16 MiB per chat.")
	}
	typ, _, _ := strings.Cut(mime, "/")
	kind := map[string]string{"image": "image_url", "audio": "input_audio", "video": "input_video"}[typ]
	return Media{kind, "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), filepath.Base(path)}, len(data), nil
}
