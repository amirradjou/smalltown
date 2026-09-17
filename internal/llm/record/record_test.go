package record

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/fake"
)

var schema = &llm.Schema{Name: "mood", Schema: llm.Object(map[string]any{
	"mood": llm.Enum("mood", []string{"calm", "tense", "cheerful"}),
})}

func TestRecordThenReplay(t *testing.T) {
	var buf bytes.Buffer
	rec := NewRecorder(fake.New(3), &buf)
	ctx := context.Background()
	reqs := []llm.Request{
		{System: "a", Output: schema, Tier: llm.Cheap},
		{System: "b", Output: schema, Tier: llm.Cheap},
		{System: "a", Output: schema, Tier: llm.Cheap}, // duplicate hash: separate entry
	}
	var want []string
	for _, r := range reqs {
		resp, err := rec.Complete(ctx, r)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, string(resp.JSON))
	}

	rp, err := NewReplayer(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if rp.Remaining() != 3 {
		t.Fatalf("remaining = %d", rp.Remaining())
	}
	// Replay out of order: hash matching must still find each entry.
	for _, i := range []int{1, 0, 2} {
		resp, err := rp.Complete(ctx, reqs[i])
		if err != nil {
			t.Fatal(err)
		}
		if string(resp.JSON) != want[i] {
			t.Fatalf("call %d: got %s want %s", i, resp.JSON, want[i])
		}
		if resp.Usage.Calls != 0 || resp.Usage.InputTokens != 0 {
			t.Fatalf("replay should report zero usage: %+v", resp.Usage)
		}
	}
	if rp.Remaining() != 0 {
		t.Fatalf("remaining = %d", rp.Remaining())
	}
	_, err = rp.Complete(ctx, reqs[0])
	if !errors.Is(err, ErrDiverged) {
		t.Fatalf("exhausted queue: err = %v", err)
	}
	_, err = rp.Complete(ctx, llm.Request{System: "never recorded", Output: schema})
	if !errors.Is(err, ErrDiverged) {
		t.Fatalf("unknown request: err = %v", err)
	}
}

func TestReplayerRejectsGarbage(t *testing.T) {
	if _, err := NewReplayer(bytes.NewReader([]byte("{not json\n"))); err == nil {
		t.Fatal("expected an error")
	}
}
