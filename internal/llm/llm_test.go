package llm

import (
	"context"
	"encoding/json"
	"testing"
)

type echo struct{}

func (echo) Complete(_ context.Context, req Request) (Response, error) {
	return Response{Text: req.System, Usage: Usage{InputTokens: 10, OutputTokens: 5}}, nil
}

func TestHashIsStableAndSensitive(t *testing.T) {
	a := Request{Prefix: "p", System: "s", Messages: []Message{{Role: "user", Text: "hi"}}, Tier: Cheap}
	b := a
	if a.Hash() != b.Hash() {
		t.Fatal("same request, different hash")
	}
	b.Messages = []Message{{Role: "user", Text: "hi!"}}
	if a.Hash() == b.Hash() {
		t.Fatal("different request, same hash")
	}
}

func TestMeterAccumulatesPerTier(t *testing.T) {
	m := NewMeter(echo{})
	for i := 0; i < 3; i++ {
		if _, err := m.Complete(context.Background(), Request{Tier: Cheap}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Complete(context.Background(), Request{Tier: Smart}); err != nil {
		t.Fatal(err)
	}
	if got := m.Usage(Cheap); got.Calls != 3 || got.InputTokens != 30 {
		t.Fatalf("cheap = %+v", got)
	}
	if got := m.Total(); got.Calls != 4 || got.OutputTokens != 20 {
		t.Fatalf("total = %+v", got)
	}
	if old := m.Reset(); old[Smart].Calls != 1 || m.Total().Calls != 0 {
		t.Fatalf("reset = %+v, total after = %+v", old, m.Total())
	}
}

func TestObjectSchema(t *testing.T) {
	s := Object(map[string]any{
		"action": Enum("what to do", []string{"continue", "talk"}),
		"reason": String("why"),
	})
	b, _ := json.Marshal(s)
	want := `{"additionalProperties":false,"properties":{"action":{"description":"what to do","enum":["continue","talk"],"type":"string"},"reason":{"description":"why","type":"string"}},"required":["action","reason"],"type":"object"}`
	if string(b) != want {
		t.Fatalf("schema = %s", b)
	}
}
