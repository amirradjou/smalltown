package embed

import (
	"context"
	"testing"
)

func TestHashIsDeterministicAndUnit(t *testing.T) {
	h := NewHash(0)
	a, _ := h.Embed(context.Background(), []string{"Tomas sold bread at the bakery"})
	b, _ := h.Embed(context.Background(), []string{"Tomas sold bread at the bakery"})
	if len(a[0]) != 256 {
		t.Fatalf("dim = %d", len(a[0]))
	}
	if got := Cosine(a[0], b[0]); got < 0.999 {
		t.Fatalf("same text cosine = %v", got)
	}
}

func TestHashRanksRelatedTextHigher(t *testing.T) {
	h := NewHash(0)
	vs, _ := h.Embed(context.Background(), []string{
		"Tomas sold bread at the bakery",
		"Bought fresh bread from Tomas this morning",
		"June walked along the river in the park",
	})
	related := Cosine(vs[0], vs[1])
	unrelated := Cosine(vs[0], vs[2])
	if related <= unrelated {
		t.Fatalf("related=%v unrelated=%v", related, unrelated)
	}
	if unrelated > 0.2 {
		t.Fatalf("unrelated similarity too high: %v", unrelated)
	}
}

func TestTokens(t *testing.T) {
	got := tokens("June walks; June walked, and June is walking to the park!")
	want := []string{"june", "walk", "june", "walk", "june", "walk", "park"}
	if len(got) != len(want) {
		t.Fatalf("tokens = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tokens = %v, want %v", got, want)
		}
	}
}
