package claude

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/amirradjou/smalltown/internal/llm"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(option.WithBaseURL(srv.URL), option.WithAPIKey("test-key"), option.WithMaxRetries(0))
}

func TestCompleteBuildsCachedPrefixAndSchema(t *testing.T) {
	var got map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5","stop_reason":"end_turn",
			"content":[{"type":"text","text":"{\"mood\":\"calm\"}"}],
			"usage":{"input_tokens":120,"output_tokens":9,"cache_read_input_tokens":100,"cache_creation_input_tokens":0}}`))
	})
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
	if string(resp.JSON) != `{"mood":"calm"}` || resp.Usage.InputTokens != 120 || resp.Usage.CacheReadTokens != 100 {
		t.Fatalf("resp = %+v", resp)
	}
	if got["model"] != DefaultSmartModel || got["max_tokens"] != float64(100) {
		t.Fatalf("model/max_tokens = %v %v", got["model"], got["max_tokens"])
	}
	system := got["system"].([]any)
	first := system[0].(map[string]any)
	if first["text"] != "PREFIX" || first["cache_control"].(map[string]any)["type"] != "ephemeral" {
		t.Fatalf("prefix block = %v", first)
	}
	if system[1].(map[string]any)["text"] != "SYSTEM" {
		t.Fatalf("system block = %v", system[1])
	}
	oc := got["output_config"].(map[string]any)
	if oc["effort"] != "low" || oc["format"].(map[string]any)["type"] != "json_schema" {
		t.Fatalf("output_config = %v", oc)
	}
	schema := oc["format"].(map[string]any)["schema"].(map[string]any)
	if schema["additionalProperties"] != false {
		t.Fatalf("schema = %v", schema)
	}
	msgs := got["messages"].([]any)
	if len(msgs) != 1 || msgs[0].(map[string]any)["role"] != "user" {
		t.Fatalf("messages = %v", msgs)
	}
}

func TestCompleteCheapTierHasNoEffort(t *testing.T) {
	var got map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"m","type":"message","role":"assistant","model":"claude-haiku-4-5","stop_reason":"end_turn","content":[{"type":"text","text":"Hello."}],"usage":{"input_tokens":1,"output_tokens":1}}`))
	})
	resp, err := c.Complete(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Text: "hi"}}, Tier: llm.Cheap})
	if err != nil || resp.Text != "Hello." {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
	if got["model"] != DefaultCheapModel {
		t.Fatalf("model = %v", got["model"])
	}
	if _, ok := got["output_config"]; ok {
		t.Fatalf("cheap tier should not send output_config: %v", got["output_config"])
	}
}

func TestCompleteErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"api error": {429, `{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`, "429"},
		"refusal":   {200, `{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"refusal","stop_details":{"type":"refusal","category":"other"},"content":[],"usage":{"input_tokens":1,"output_tokens":1}}`, "refused"},
		"truncated": {200, `{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"max_tokens","content":[{"type":"text","text":"{\"mood\":"}],"usage":{"input_tokens":1,"output_tokens":1}}`, "truncated"},
		"not json":  {200, `{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"end_turn","content":[{"type":"text","text":"nope"}],"usage":{"input_tokens":1,"output_tokens":1}}`, "invalid JSON"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			})
			_, err := c.Complete(context.Background(), llm.Request{Output: &llm.Schema{Name: "mood", Schema: llm.Object(nil)}})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}
