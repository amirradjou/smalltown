package fake

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/amirradjou/smalltown/internal/llm"
)

var decide = &llm.Schema{Name: "decide", Schema: llm.Object(map[string]any{
	"action":   llm.Enum("what to do", []string{"continue", "talk", "do"}),
	"target":   llm.Enum("who", []string{"Mira Okafor", "Tomas Berg"}),
	"reason":   llm.String("why"),
	"priority": llm.Int("1-10"),
	"steps":    llm.Array("steps", llm.Object(map[string]any{"at": llm.String("time"), "what": llm.String("activity")})),
})}

func TestGeneratesValidOutputDeterministically(t *testing.T) {
	req := llm.Request{System: "decide", Output: decide, Tier: llm.Cheap}
	a, err := New(1).Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := New(1).Complete(context.Background(), req)
	if string(a.JSON) != string(b.JSON) {
		t.Fatalf("not deterministic:\n%s\n%s", a.JSON, b.JSON)
	}
	c, _ := New(2).Complete(context.Background(), req)
	if string(a.JSON) == string(c.JSON) {
		t.Fatalf("seed ignored: %s", a.JSON)
	}

	var out struct {
		Action   string `json:"action"`
		Target   string `json:"target"`
		Reason   string `json:"reason"`
		Priority int    `json:"priority"`
		Steps    []struct{ At, What string }
	}
	if err := a.Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Action != "continue" && out.Action != "talk" && out.Action != "do" {
		t.Fatalf("action %q not from enum", out.Action)
	}
	if out.Target != "Mira Okafor" && out.Target != "Tomas Berg" {
		t.Fatalf("target %q not from enum", out.Target)
	}
	if out.Priority < 1 || out.Priority > 10 || out.Reason == "" || len(out.Steps) == 0 {
		t.Fatalf("bad output: %+v", out)
	}
	if a.Usage.OutputTokens == 0 || a.Usage.InputTokens == 0 {
		t.Fatalf("usage not estimated: %+v", a.Usage)
	}
}

func TestHandlerOverridesSchema(t *testing.T) {
	c := New(1)
	c.Handlers["decide"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		return map[string]any{"action": "talk", "target": "Tomas Berg", "reason": req.System, "priority": 5, "steps": []any{}}, nil
	}
	resp, err := c.Complete(context.Background(), llm.Request{System: "because", Output: decide})
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Action, Reason string }
	if err := resp.Decode(&out); err != nil || out.Action != "talk" || out.Reason != "because" {
		t.Fatalf("handler not used: %s (%v)", resp.JSON, err)
	}
}

func TestTextWithoutSchema(t *testing.T) {
	resp, err := New(7).Complete(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Text: "hello"}}})
	if err != nil || resp.Text == "" || resp.JSON != nil {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
}
