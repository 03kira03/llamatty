// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package engine

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// GGUFInfo describes on-disk tensors. Loading the selected backend is still
// necessary to establish runtime compatibility.
type GGUFInfo struct {
	Arch, Quant                                string
	Version, Context, Parameters, Bytes, Parts uint64
	ChatTemplate, UnknownTensor                bool
}

var fileTypes = map[uint64]string{
	0: "F32", 1: "F16", 2: "Q4_0", 3: "Q4_1", 7: "Q8_0", 8: "Q5_0", 9: "Q5_1",
	10: "Q2_K", 11: "Q3_K_S", 12: "Q3_K_M", 13: "Q3_K_L", 14: "Q4_K_S", 15: "Q4_K_M",
	16: "Q5_K_S", 17: "Q5_K_M", 18: "Q6_K", 19: "IQ2_XXS", 20: "IQ2_XS", 21: "Q2_K_S",
	22: "IQ3_XS", 23: "IQ3_XXS", 24: "IQ1_S", 25: "IQ4_NL", 26: "IQ3_S", 27: "IQ3_M",
	28: "IQ2_S", 29: "IQ2_M", 30: "IQ4_XS", 31: "IQ1_M", 32: "BF16", 36: "TQ1_0",
	37: "TQ2_0", 38: "MXFP4_MOE", 39: "NVFP4", 40: "Q1_0", 41: "Q2_0", 42: "F8_E4M3", 143: "PTQ1_0",
}

// ggml tensor type IDs differ from general.file_type. Only assume byte
// lengths for known block layouts. New layouts can still run in llama.cpp.
var layouts = map[uint64]struct{ block, bytes uint64 }{
	0: {1, 4}, 1: {1, 2}, 2: {32, 18}, 3: {32, 20}, 6: {32, 22}, 7: {32, 24}, 8: {32, 34}, 9: {32, 36},
	10: {256, 84}, 11: {256, 110}, 12: {256, 144}, 13: {256, 176}, 14: {256, 210}, 15: {256, 292},
	24: {1, 1}, 25: {1, 2}, 26: {1, 4}, 27: {1, 8}, 28: {1, 8}, 30: {1, 2},
}

func InspectGGUF(path string) (GGUFInfo, error) {
	p, err := ModelPath(path)
	if err != nil {
		return GGUFInfo{}, err
	}
	first, err := readPart(p, 0)
	if err != nil {
		return GGUFInfo{}, err
	}
	if first.Arch == "" {
		return GGUFInfo{}, errors.New("missing model architecture")
	}
	if first.Arch == "clip" || first.Arch == "mtmd" {
		return GGUFInfo{}, errors.New("projector file. Select the main model")
	}
	if first.Parts > 1 {
		ext := filepath.Ext(p)
		suffix := fmt.Sprintf("-00001-of-%05d%s", first.Parts, ext)
		if !strings.HasSuffix(p, suffix) {
			return GGUFInfo{}, errors.New("select the first -00001-of-...gguf shard")
		}
		base := strings.TrimSuffix(p, suffix)
		for i := uint64(1); i < first.Parts; i++ {
			name := fmt.Sprintf("%s-%05d-of-%05d%s", base, i+1, first.Parts, ext)
			part, err := readPart(name, i)
			if err != nil {
				return GGUFInfo{}, fmt.Errorf("shard %d: %w", i+1, err)
			}
			if part.Parts != first.Parts || part.Version != first.Version || (part.Arch != "" && part.Arch != first.Arch) ||
				part.Parameters > math.MaxUint64-first.Parameters || part.Bytes > math.MaxUint64-first.Bytes {
				return GGUFInfo{}, fmt.Errorf("inconsistent shard %d", i+1)
			}
			first.Parameters += part.Parameters
			first.Bytes += part.Bytes
			first.UnknownTensor = first.UnknownTensor || part.UnknownTensor
		}
	}
	if first.Parameters == 0 {
		return GGUFInfo{}, errors.New("no model tensors")
	}
	return first, nil
}

// PrepareGGUF validates a managed server's model and returns the path to
// pass to llama.cpp, which constructs split filenames with lowercase .gguf.
// Keep any temporary links alive until the process exits.
func PrepareGGUF(path string) (string, func(), error) {
	info, err := InspectGGUF(path)
	if err != nil {
		return "", nil, err
	}
	ext := filepath.Ext(path)
	if info.Parts == 1 || ext == ".gguf" {
		return path, func() {}, nil
	}
	// On case-insensitive volumes the lowercase spelling already works.
	base := strings.TrimSuffix(path, fmt.Sprintf("-00001-of-%05d%s", info.Parts, ext))
	names := make([]string, info.Parts)
	needLinks := false
	for i := range names {
		name := fmt.Sprintf("%s-%05d-of-%05d", base, i+1, info.Parts)
		names[i] = name + ext
		src, err := os.Stat(names[i])
		if err != nil {
			return "", nil, err
		}
		lower, err := os.Stat(name + ".gguf")
		if err != nil || !os.SameFile(src, lower) {
			needLinks = true
		}
	}
	if !needLinks {
		return strings.TrimSuffix(path, ext) + ".gguf", func() {}, nil
	}
	return linkShards(names, ext)
}

func linkShards(names []string, ext string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "llamatty-shards-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	var first string
	for i, path := range names {
		link := filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), ext)+".gguf")
		abs, err := filepath.Abs(path)
		if err == nil {
			err = os.Symlink(abs, link)
			if err != nil {
				// Windows may restrict symlink creation.
				err = os.Link(abs, link)
			}
		}
		if err != nil {
			cleanup()
			return "", nil, fmt.Errorf("cannot link shard %d for llama.cpp: %w", i+1, err)
		}
		if i == 0 {
			first = link
		}
	}
	return first, cleanup, nil
}

const headerLimit = 256 << 20

// Keep the first read error and bound work independently of file size.
// Token strings and templates are skipped, never allocated or displayed.
type ggReader struct {
	*bufio.Reader
	pos uint64
	err error
}

func (r *ggReader) number(n int) uint64 {
	if r.err != nil {
		return 0
	}
	var b [8]byte
	_, r.err = io.ReadFull(r.Reader, b[:n])
	r.pos += uint64(n)
	return binary.LittleEndian.Uint64(b[:])
}

func (r *ggReader) skip(n uint64) {
	if r.err != nil {
		return
	}
	if n > headerLimit {
		r.err = errors.New("metadata too large")
		return
	}
	_, r.err = r.Discard(int(n))
	r.pos += n
}

func (r *ggReader) label() string {
	n := r.number(8)
	if r.err != nil {
		return ""
	}
	if n > 1024 {
		r.err = errors.New("invalid GGUF key or label length")
		return ""
	}
	b := make([]byte, n)
	_, r.err = io.ReadFull(r.Reader, b)
	r.pos += n
	return string(b)
}

// For strings and arrays return the length. For scalar values return the bits.
func (r *ggReader) value(kind uint64) uint64 {
	sizes := [...]int{1, 1, 2, 2, 4, 4, 4, 1, 0, 0, 8, 8, 8}
	switch kind {
	case 8:
		n := r.number(8)
		r.skip(n)
		return n
	case 9:
		elem, n := r.number(4), r.number(8)
		if elem >= uint64(len(sizes)) || elem == 9 || n > 16<<20 {
			r.err = errors.New("invalid or oversized GGUF array")
			return 0
		}
		if elem == 8 {
			for i := uint64(0); i < n && r.err == nil; i++ {
				r.skip(r.number(8))
			}
		} else {
			r.skip(n * uint64(sizes[elem]))
		}
		return n
	default:
		if kind >= uint64(len(sizes)) {
			r.err = errors.New("unknown GGUF value type")
			return 0
		}
		return r.number(sizes[kind])
	}
}

func readPart(path string, index uint64) (GGUFInfo, error) {
	var m GGUFInfo
	st, err := os.Stat(path)
	if err != nil {
		return m, err
	}
	if !st.Mode().IsRegular() {
		return m, errors.New("expected a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()
	m.Bytes = uint64(st.Size())
	r := ggReader{Reader: bufio.NewReaderSize(io.LimitReader(f, headerLimit), 32<<10)}
	if r.number(4) != 0x46554747 {
		return m, errors.New("invalid GGUF signature")
	}
	m.Version = r.number(4)
	if m.Version != 2 && m.Version != 3 {
		return m, errors.New("expected little-endian GGUF v2 or v3")
	}
	tensors, keys := r.number(8), r.number(8)
	if tensors > 1<<20 || keys > 65536 {
		return m, errors.New("oversized GGUF header")
	}
	align, part := uint64(32), uint64(0)
	var splitTensors uint64
	m.Parts = 1
	contexts := map[string]uint64{}
	for i := uint64(0); i < keys && r.err == nil; i++ {
		key, kind := r.label(), r.number(4)
		if key == "general.architecture" || key == "general.type" {
			if kind != 8 {
				return m, errors.New("expected GGUF string")
			}
			value := r.label()
			if key == "general.architecture" {
				if len(value) > 64 || strings.IndexFunc(value, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
					return m, errors.New("invalid architecture label")
				}
				m.Arch = value
			} else if value == "adapter" || value == "imatrix" || value == "mmproj" {
				return m, fmt.Errorf("%s file. Select the base model", value)
			}
			continue
		}
		v := r.value(kind)
		switch key {
		case "general.file_type":
			m.Quant = fileTypes[v]
		case "general.alignment":
			align = v
		case "split.no":
			part = v
		case "split.count":
			if v == 0 && kind != 2 { // GGUF_UINT16
				return m, errors.New("invalid shard count")
			}
			m.Parts = v
		case "split.tensors.count":
			if kind == 5 { // GGUF_INT32
				splitTensors = v
			}
		case "tokenizer.chat_template":
			m.ChatTemplate = kind == 8 && v > 0
		default:
			if arch, ok := strings.CutSuffix(key, ".context_length"); ok {
				contexts[arch] = v
			}
		}
	}
	if r.err != nil {
		return m, fmt.Errorf("GGUF metadata: %w", r.err)
	}
	m.Context = contexts[m.Arch]
	if part != index {
		return m, errors.New("wrong shard. Select the first part")
	}
	// Some single-file exports (e.g. Qwen2.5 Coder) use zero for
	// split.count. Require the complete tensor set in an unnumbered file.
	if m.Parts == 0 && part == 0 && tensors > 0 && splitTensors == tensors && !shardName.MatchString(path) {
		m.Parts = 1
	}
	if m.Parts == 0 || m.Parts > 1024 {
		return m, errors.New("invalid shard count")
	}
	if align == 0 || align > 1<<20 || align&(align-1) != 0 {
		return m, errors.New("invalid tensor alignment")
	}
	var end uint64
	for i := uint64(0); i < tensors; i++ {
		name := r.label()
		dims := r.number(4)
		if name == "" || dims < 1 || dims > 4 {
			return m, errors.New("invalid tensor descriptor")
		}
		count := uint64(1)
		for j := uint64(0); j < dims; j++ {
			d := r.number(8)
			if d == 0 || d > math.MaxUint64/count {
				return m, errors.New("invalid tensor dimensions")
			}
			count *= d
		}
		kind, offset := r.number(4), r.number(8)
		if r.err != nil || count > math.MaxUint64-m.Parameters || offset%align != 0 || offset >= m.Bytes {
			return m, errors.New("invalid tensor offset or size")
		}
		m.Parameters += count
		size := uint64(1)
		if l, ok := layouts[kind]; ok {
			if count%l.block != 0 || count/l.block > math.MaxUint64/l.bytes {
				return m, errors.New("invalid tensor block size")
			}
			size = count / l.block * l.bytes
		} else {
			m.UnknownTensor = true
		}
		if size > m.Bytes-offset {
			return m, errors.New("truncated tensor data")
		}
		end = max(end, offset+size)
	}
	start := (r.pos + align - 1) &^ (align - 1)
	if start > m.Bytes || end > m.Bytes-start {
		return m, errors.New("truncated tensor data")
	}
	return m, nil
}
