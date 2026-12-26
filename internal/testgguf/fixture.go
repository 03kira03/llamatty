// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

// Package testgguf constructs tiny synthetic files for offline parser and UI tests.
package testgguf

import (
	"bytes"
	"encoding/binary"
)

// File contains one F32 tensor with two scalar weights and a minimal tokenizer.
// It exercises structural checks only, never actual inference.
func File(arch string, part, total uint16) []byte {
	var b bytes.Buffer
	write := func(v any) {
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	label := func(s string) { write(uint64(len(s))); b.WriteString(s) }
	key := func(k string, kind uint32) { label(k); write(kind) }
	b.WriteString("GGUF")
	write(uint32(3))
	write(uint64(1))
	write(uint64(10))
	key("split.no", 2)
	write(part)
	key("split.count", 2)
	write(total)
	key("split.tensors.count", 5)
	write(int32(max(total, 1))) // Each file contains one tensor, even for an unsplit export.
	key("general.type", 8)
	label("model")
	key(arch+".context_length", 4)
	write(uint32(8192))
	key("general.architecture", 8)
	label(arch)
	key("general.file_type", 4)
	write(uint32(0))
	key("tokenizer.ggml.tokens", 9)
	write(uint32(8))
	write(uint64(2))
	label("A")
	label("B")
	key("tokenizer.ggml.scores", 9)
	write(uint32(6))
	write(uint64(2))
	write([2]float32{})
	key("tokenizer.chat_template", 8)
	label("{{ messages }}")
	label("weight")
	write(uint32(1))
	write(uint64(2))
	write(uint32(0))
	write(uint64(0))
	for b.Len()%32 != 0 {
		b.WriteByte(0)
	}
	write([2]float32{})
	return b.Bytes()
}
