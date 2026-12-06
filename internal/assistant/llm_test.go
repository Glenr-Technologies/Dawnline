// Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
//
// Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the
// specific language governing permissions and limitations
// under the License.

package assistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/config"
)

func TestOpenAIAdapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model    string `json:"model"`
			Messages []struct{ Role, Content string }
		}
		json.NewDecoder(r.Body).Decode(&in)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" ||
			in.Model != "m" || len(in.Messages) != 2 || in.Messages[0].Role != "system" {
			t.Errorf("unexpected request: %s %+v", r.URL.Path, in)
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"hi"}}]}`))
	}))
	defer srv.Close()

	llm, _ := NewLLM(config.Assistant{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, srv.Client())
	got, err := llm.Complete(context.Background(), "sys", "user")
	if err != nil || got != "hi" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestAnthropicAdapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			System string `json:"system"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "k" || in.System != "sys" {
			t.Errorf("unexpected request: %s %+v", r.URL.Path, in)
		}
		w.Write([]byte(`{"content":[{"type":"text","text":"hello"}]}`))
	}))
	defer srv.Close()

	llm, _ := NewLLM(config.Assistant{Provider: "anthropic", BaseURL: srv.URL, APIKey: "k", Model: "m"}, srv.Client())
	got, err := llm.Complete(context.Background(), "sys", "user")
	if err != nil || got != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestLLMErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "overloaded", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	llm, _ := NewLLM(config.Assistant{Provider: "openai", BaseURL: srv.URL, Model: "m"}, srv.Client())
	if _, err := llm.Complete(context.Background(), "s", "u"); err == nil {
		t.Fatal("want an error")
	}
}
