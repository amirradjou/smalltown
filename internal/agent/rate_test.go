package agent

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/fake"
)

func TestFlushRatesInOneCall(t *testing.T) {
	f := fake.New(1)
	calls := 0
	f.Handlers["rate_importance"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		calls++
		if !strings.Contains(req.System, "1. I saw Tomas Berg") || !strings.Contains(req.System, "Return exactly 3 scores") {
			t.Errorf("prompt = %s", req.System)
		}
		return map[string]any{"scores": []int{2, 9, 42}}, nil
	}
	a := newAgent(t, loadTown(t), "Mira Okafor", f)
	now := clock.At(1, 7, 0)
	a.Observe(now, "I saw Tomas Berg at the bakery.")
	a.Observe(now, "Tomas told me the bakery might close.")
	a.Observe(now, "I thought: that can't be right.")
	n, err := a.Flush(context.Background())
	if err != nil || n != 3 || calls != 1 {
		t.Fatalf("n=%d err=%v calls=%d", n, err, calls)
	}
	ms := a.Memory.All()
	if ms[0].Importance != 2 || ms[1].Importance != 9 || ms[2].Importance != 10 {
		t.Fatalf("importances = %d %d %d", ms[0].Importance, ms[1].Importance, ms[2].Importance)
	}
	if a.Pending() != 0 {
		t.Fatal("pending not cleared")
	}
	if n, err := a.Flush(context.Background()); n != 0 || err != nil || calls != 1 {
		t.Fatal("empty flush should not call the model")
	}
}

func TestFlushMismatchFallsBack(t *testing.T) {
	f := fake.New(1)
	f.Handlers["rate_importance"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		return map[string]any{"scores": []int{5}}, nil
	}
	a := newAgent(t, loadTown(t), "Mira Okafor", f)
	a.Observe(clock.At(1, 7, 0), "one")
	a.Observe(clock.At(1, 7, 0), "two")
	n, err := a.Flush(context.Background())
	if !errors.Is(err, ErrRatingMismatch) || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	for _, m := range a.Memory.All() {
		if m.Importance != DefaultImportance {
			t.Fatalf("importance = %d", m.Importance)
		}
	}
}
