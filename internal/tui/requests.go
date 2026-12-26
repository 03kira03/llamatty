// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"llamatty/internal/attachment"
)

type requestOptions struct {
	mode, model string
	tools       []json.RawMessage
	parts       map[int][]attachment.Media
	usage       *int
}

func (o requestOptions) addTo(payload map[string]any, history []message, offset int) {
	if o.model != "" {
		payload["model"] = o.model
	}
	if len(o.tools) > 0 {
		payload["tools"] = o.tools
		payload["tool_choice"] = "auto"
	}
	payload["stream_options"] = map[string]bool{"include_usage": true}
	if len(o.parts) == 0 {
		return
	}
	items := make([]any, len(history))
	for i, m := range history {
		items[i] = m
		files := o.parts[i-offset]
		if len(files) == 0 {
			continue
		}
		parts := make([]any, 0, len(files)+1)
		for _, p := range files {
			parts = append(parts, map[string]any{"type": p.Kind, p.Kind: map[string]string{"url": p.URL}})
		}
		parts = append(parts, map[string]any{"type": "text", "text": m.Content})
		items[i] = map[string]any{"role": m.Role, "content": parts}
	}
	payload["messages"] = items
}

// Embedding and ranking requests are independent. Send only the latest input.
func (b *server) vectorRequest(ctx context.Context, o requestOptions, input string, emit func(string)) error {
	path := "/v1/embeddings"
	payload := map[string]any{"input": input}
	var docs []string
	if o.mode == "rerank" {
		path = "/v1/rerank"
		lines := strings.Split(input, "\n")
		for _, s := range lines[1:] {
			if strings.TrimSpace(s) != "" {
				docs = append(docs, s)
			}
		}
		if len(docs) == 0 {
			return errors.New("Enter a query, then one document per line (Ctrl+J).")
		}
		payload = map[string]any{"query": lines[0], "documents": docs}
	}
	if o.model != "" {
		payload["model"] = o.model
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", b.base+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var result struct {
		Error   struct{ Message string }
		Data    []struct{ Embedding []float64 }
		Results []struct {
			Index int
			Score float64 `json:"relevance_score"`
		}
		Usage struct {
			Total int `json:"total_tokens"`
		}
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&result)
	if resp.StatusCode != 200 || result.Error.Message != "" {
		return fmt.Errorf("%s %s", resp.Status, result.Error.Message)
	}
	if err != nil {
		return err
	}
	if o.usage != nil {
		*o.usage = result.Usage.Total
	}
	if o.mode == "rerank" {
		if len(result.Results) == 0 {
			return errors.New("No results. Check the reranker model.")
		}
		for _, row := range result.Results {
			if row.Index < 0 || row.Index >= len(docs) {
				return errors.New("Invalid document index.")
			}
			emit(fmt.Sprintf("%.4f   %s\n", row.Score, docs[row.Index]))
		}
	} else {
		if len(result.Data) == 0 || len(result.Data[0].Embedding) == 0 {
			return errors.New("No embedding. Check the model and pooling.")
		}
		v := result.Data[0].Embedding
		raw, _ := json.Marshal(v[:min(12, len(v))])
		emit(fmt.Sprintf("Embedding / %d dimensions / first %d values\n%s", len(v), min(12, len(v)), raw))
	}
	return nil
}
