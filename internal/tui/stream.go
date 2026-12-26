// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// llama-server sends one JSON object per SSE data line, ending with [DONE].
func readStream(r io.Reader, emit func(string), usage ...*int) (float64, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 8192), 4<<20)
	var speed float64
	finished := false
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(line[5:])
		if data == "[DONE]" {
			return speed, nil
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string

					Tools []struct {
						Index    int
						Function struct{ Name, Arguments string }
					} `json:"tool_calls"`
				}
				Finish string `json:"finish_reason"`
			}
			Usage struct {
				Total int `json:"total_tokens"`
			}
			Timings struct {
				Speed float64 `json:"predicted_per_second"`
			}
			Error *struct{ Message string }
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return speed, fmt.Errorf("invalid stream: %w", err)
		}
		if chunk.Error != nil {
			return speed, errors.New(chunk.Error.Message)
		}
		if len(usage) > 0 && usage[0] != nil && chunk.Usage.Total > 0 {
			*usage[0] = chunk.Usage.Total
		}
		if chunk.Timings.Speed > 0 {
			speed = chunk.Timings.Speed
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		item := chunk.Choices[0]
		for _, call := range item.Delta.Tools {
			if call.Function.Name != "" {
				emit(fmt.Sprintf("\n[Function %d / %s / not executed]\n", call.Index+1, call.Function.Name))
			}
			if call.Function.Arguments != "" {
				emit(call.Function.Arguments)
			}
		}
		if item.Delta.Content != "" {
			emit(item.Delta.Content)
		}
		if item.Finish != "" {
			finished = true
		}
	}
	if err := scanner.Err(); err != nil {
		return speed, err
	}
	if finished {
		return speed, nil
	}
	return speed, io.ErrUnexpectedEOF
}
