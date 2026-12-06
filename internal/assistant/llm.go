// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/glenr-technologies/dawnline/internal/config"
)

// LLM turns a system prompt and a user message into text.
type LLM interface {
	Complete(ctx context.Context, system, user string) (string, error)
}

// NewLLM returns the provider the installation configured.
func NewLLM(cfg config.Assistant, client *http.Client) (LLM, error) {
	switch cfg.Provider {
	case "openai":
		return &openAI{cfg: cfg, client: client}, nil
	case "anthropic":
		if cfg.BaseURL == "" {
			cfg.BaseURL = "https://api.anthropic.com"
		}
		return &anthropic{cfg: cfg, client: client}, nil
	}
	return nil, fmt.Errorf("unknown LLM provider %q", cfg.Provider)
}

const maxTokens = 1500

// openAI talks to any OpenAI-compatible chat completions API, which
// covers most hosted and self-hosted model servers.
type openAI struct {
	cfg    config.Assistant
	client *http.Client
}

func (o *openAI) Complete(ctx context.Context, system, user string) (string, error) {
	body := map[string]any{
		"model":      o.cfg.Model,
		"max_tokens": maxTokens,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	headers := map[string]string{}
	if o.cfg.APIKey != "" {
		headers["Authorization"] = "Bearer " + o.cfg.APIKey
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	url := strings.TrimRight(o.cfg.BaseURL, "/") + "/chat/completions"
	if err := post(ctx, o.client, url, headers, body, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("llm: empty response")
	}
	return out.Choices[0].Message.Content, nil
}

// anthropic talks to the Anthropic Messages API.
type anthropic struct {
	cfg    config.Assistant
	client *http.Client
}

func (a *anthropic) Complete(ctx context.Context, system, user string) (string, error) {
	body := map[string]any{
		"model":      a.cfg.Model,
		"max_tokens": maxTokens,
		"system":     system,
		"messages":   []map[string]string{{"role": "user", "content": user}},
	}
	headers := map[string]string{"x-api-key": a.cfg.APIKey, "anthropic-version": "2023-06-01"}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/v1/messages"
	if err := post(ctx, a.client, url, headers, body, &out); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	if b.Len() == 0 {
		return "", fmt.Errorf("llm: empty response")
	}
	return b.String(), nil
}

func post(ctx context.Context, client *http.Client, url string, headers map[string]string, in, out any) error {
	data, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		// The body can echo the request, so keep only a little of it.
		return fmt.Errorf("llm: %s: %.200s", resp.Status, body)
	}
	return json.Unmarshal(body, out)
}
