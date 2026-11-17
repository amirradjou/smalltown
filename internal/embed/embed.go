// Package embed turns text into vectors for memory retrieval.
package embed

import (
	"context"
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

// Embedder maps texts to unit-length vectors. Every vector from one Embedder
// has the same dimension.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// Cosine returns the cosine similarity of two vectors of equal length.
func Cosine(a, b []float32) float32 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(na) * math.Sqrt(nb)))
}

// Hash is a feature-hashing bag-of-words embedder: deterministic, offline and
// good enough for lexical overlap ("Tomas bakery bread" ≈ "bread from Tomas").
// It is the default so that fake runs and tests need no model.
type Hash struct {
	Dim int
}

// NewHash returns a Hash embedder with the given dimension (256 if <= 0).
func NewHash(dim int) *Hash {
	if dim <= 0 {
		dim = 256
	}
	return &Hash{Dim: dim}
}

// Embed implements Embedder.
func (h *Hash) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = h.one(t)
	}
	return out, nil
}

func (h *Hash) one(text string) []float32 {
	v := make([]float32, h.Dim)
	for _, tok := range tokens(text) {
		f := fnv.New32a()
		f.Write([]byte(tok))
		x := f.Sum32()
		idx := int(x % uint32(h.Dim))
		// Use one hash bit as the sign so collisions tend to cancel out.
		if (x>>31)&1 == 1 {
			v[idx] -= 1
		} else {
			v[idx] += 1
		}
	}
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	if n > 0 {
		s := float32(1 / math.Sqrt(n))
		for i := range v {
			v[i] *= s
		}
	}
	return v
}

var stopwords = map[string]bool{
	"the": true, "a": true, "an": true, "and": true, "to": true, "of": true, "at": true,
	"in": true, "on": true, "is": true, "was": true, "i": true, "it": true, "with": true,
	"for": true, "that": true, "this": true, "he": true, "she": true, "they": true,
}

func tokens(text string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		w := cur.String()
		cur.Reset()
		if len(w) < 2 || stopwords[w] {
			return
		}
		// Crude stemming so "walks" ≈ "walk" ≈ "walked"; the stem keeps >= 3 chars.
		for _, suf := range []string{"ing", "ed", "s"} {
			if len(w)-len(suf) >= 3 && strings.HasSuffix(w, suf) {
				w = strings.TrimSuffix(w, suf)
				break
			}
		}
		out = append(out, w)
	}
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}
