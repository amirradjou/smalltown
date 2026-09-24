package record

import (
	"bytes"
	"context"
	"encoding/json"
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

func TestResumerReplaysThenGoesLive(t *testing.T) {
	var buf bytes.Buffer
	ctx := context.Background()
	rec := NewRecorder(fake.New(1), &buf)
	a := llm.Request{System: "a", Output: schema}
	b := llm.Request{System: "b", Output: schema}
	wantA, _ := rec.Complete(ctx, a)

	live := fake.New(99)
	rs, err := NewResumer(bytes.NewReader(buf.Bytes()), live)
	if err != nil {
		t.Fatal(err)
	}
	// While a recorded call remains, an unknown request is divergence.
	if _, err := rs.Complete(ctx, b); !errors.Is(err, ErrDiverged) {
		t.Fatalf("err = %v", err)
	}
	got, err := rs.Complete(ctx, a)
	if err != nil || string(got.JSON) != string(wantA.JSON) {
		t.Fatalf("replayed = %s (%v), want %s", got.JSON, err, wantA.JSON)
	}
	// Recording exhausted: new requests go to the live client.
	got, err = rs.Complete(ctx, b)
	wantB, _ := live.Complete(ctx, b)
	if err != nil || string(got.JSON) != string(wantB.JSON) || got.Usage.OutputTokens == 0 {
		t.Fatalf("live = %+v (%v), want %s", got, err, wantB.JSON)
	}
	if rs.Replayed() != 1 {
		t.Fatalf("replayed = %d", rs.Replayed())
	}

	// Appending continues the sequence numbers.
	var more bytes.Buffer
	rec2 := NewRecorderAt(live, &more, rs.Replayed())
	if _, err := rec2.Complete(ctx, b); err != nil {
		t.Fatal(err)
	}
	var e Entry
	if err := json.Unmarshal(more.Bytes(), &e); err != nil || e.Seq != 2 {
		t.Fatalf("appended entry = %+v (%v)", e, err)
	}
}
