package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/llm"
)

func TestCompleteSendsSchemaAndParsesJSON(t *testing.T) {
	var got chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(`{"message":{"role":"assistant","content":"{\"mood\":\"calm\"}"},"done":true,"done_reason":"stop","prompt_eval_count":21,"eval_count":8}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "qwen2.5:3b")
	c.Models[llm.Smart] = "bigger"
	c.Seed = 7
	req := llm.Request{
		Prefix:    "PREFIX",
		System:    "SYSTEM",
		Messages:  []llm.Message{{Role: "user", Text: "Pick a mood."}},
		Output:    &llm.Schema{Name: "mood", Schema: llm.Object(map[string]any{"mood": llm.Enum("m", []string{"calm", "tense"})})},
		MaxTokens: 100,
		Tier:      llm.Smart,
	}
	resp, err := c.Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.JSON) != `{"mood":"calm"}` || resp.Usage.InputTokens != 21 || resp.Usage.OutputTokens != 8 {
		t.Fatalf("resp = %+v", resp)
	}
	if got.Model != "bigger" || got.Stream || got.Format["type"] != "object" {
		t.Fatalf("request = %+v", got)
	}
	if got.Messages[0].Role != "system" || !strings.HasPrefix(got.Messages[0].Content, "PREFIX\n\nSYSTEM") || got.Messages[1].Content != "Pick a mood." {
		t.Fatalf("messages = %+v", got.Messages)
	}
	if got.Options["seed"] != float64(7) || got.Options["num_predict"] != float64(100) {
		t.Fatalf("options = %+v", got.Options)
	}
}

func TestCompleteErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"server error": {500, `{"error":"model not found"}`, "model not found"},
		"truncated":    {200, `{"message":{"content":"{\"mood\":"},"done":true,"done_reason":"length"}`, "truncated"},
		"invalid json": {200, `{"message":{"content":"not json"},"done":true,"done_reason":"stop"}`, "invalid JSON"},
		"garbage body": {200, `<html>`, "200 OK"},
		"no model":     {200, ``, "no model"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := New(srv.URL, "m")
			if name == "no model" {
				c.Models = map[llm.Tier]string{}
			}
			_, err := c.Complete(context.Background(), llm.Request{Output: &llm.Schema{Name: "mood", Schema: llm.Object(nil)}})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTextWithoutSchema(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"message":{"content":"  Hello there.  "},"done":true,"done_reason":"stop"}`))
	}))
	defer srv.Close()
	resp, err := New(srv.URL, "m").Complete(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Text: "hi"}}})
	if err != nil || resp.Text != "Hello there." || resp.JSON != nil {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
}

func TestHostDefaults(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "")
	if c := New("", "m"); c.Host != DefaultHost {
		t.Fatalf("host = %s", c.Host)
	}
	if c := New("myhost:1234", "m"); c.Host != "http://myhost:1234" {
		t.Fatalf("host = %s", c.Host)
	}
}
