// Package memory is a character's memory stream: an append-only list of
// observations, plans and reflections, retrieved by a blend of recency,
// importance and relevance (after Park et al., "Generative Agents").
package memory

import (
	"context"
	"math"
	"sort"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
)

// Kind classifies a memory.
type Kind string

const (
	KindObservation Kind = "observation" // something perceived or done
	KindPlan        Kind = "plan"        // a plan the character made
	KindReflection  Kind = "reflection"  // a higher-level belief formed from other memories
)

// Memory is one entry in a stream. Importance is 1–10 and is rated once when
// the memory is written. LastAccess is bumped whenever retrieval returns it.
type Memory struct {
	ID         int        `json:"id"`
	Owner      string     `json:"owner"`
	Time       clock.Time `json:"time"`
	Kind       Kind       `json:"kind"`
	Text       string     `json:"text"`
	Importance int        `json:"importance"`
	LastAccess clock.Time `json:"last_access"`
	Embedding  []float32  `json:"-"`
}

// Weights tunes retrieval. Scores are each normalised to roughly [0,1] before
// weighting; Decay is the per-hour recency factor.
type Weights struct {
	Recency    float64
	Importance float64
	Relevance  float64
	Decay      float64
}

// DefaultWeights is the paper's configuration.
var DefaultWeights = Weights{Recency: 1, Importance: 1, Relevance: 1, Decay: 0.995}

// Stream is the memory stream of one character. It is not safe for concurrent
// use; the simulation drives each character from one goroutine.
type Stream struct {
	Owner    string
	embedder embed.Embedder
	weights  Weights
	mems     []*Memory
	nextID   int
}

// NewStream returns an empty stream for owner.
func NewStream(owner string, e embed.Embedder) *Stream {
	return &Stream{Owner: owner, embedder: e, weights: DefaultWeights, nextID: 1}
}

// SetWeights replaces the retrieval weights.
func (s *Stream) SetWeights(w Weights) { s.weights = w }

// Add embeds and appends a memory, returning the stored copy with its ID.
// Importance outside 1–10 is clamped.
func (s *Stream) Add(ctx context.Context, m Memory) (*Memory, error) {
	vecs, err := s.embedder.Embed(ctx, []string{m.Text})
	if err != nil {
		return nil, err
	}
	m.Embedding = vecs[0]
	m.Owner = s.Owner
	m.ID = s.nextID
	s.nextID++
	m.Importance = min(10, max(1, m.Importance))
	if m.LastAccess == 0 {
		m.LastAccess = m.Time
	}
	p := &m
	s.mems = append(s.mems, p)
	return p, nil
}

// Len returns the number of memories.
func (s *Stream) Len() int { return len(s.mems) }

// All returns every memory in insertion order.
func (s *Stream) All() []*Memory { return append([]*Memory(nil), s.mems...) }

// Recent returns the last n memories in insertion order.
func (s *Stream) Recent(n int) []*Memory {
	if n >= len(s.mems) {
		return s.All()
	}
	return append([]*Memory(nil), s.mems[len(s.mems)-n:]...)
}

// Since returns memories with Time >= t in insertion order.
func (s *Stream) Since(t clock.Time) []*Memory {
	var out []*Memory
	for _, m := range s.mems {
		if m.Time >= t {
			out = append(out, m)
		}
	}
	return out
}

// Retrieve returns the k memories most relevant to query at time now, ordered
// by score, and marks them as accessed. Ties keep insertion order.
func (s *Stream) Retrieve(ctx context.Context, query string, now clock.Time, k int) ([]*Memory, error) {
	if len(s.mems) == 0 || k <= 0 {
		return nil, nil
	}
	vecs, err := s.embedder.Embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	scored := s.score(vecs[0], now)
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
	if k > len(scored) {
		k = len(scored)
	}
	out := make([]*Memory, k)
	for i := range out {
		out[i] = scored[i].m
		out[i].LastAccess = now
	}
	return out, nil
}

type scored struct {
	m     *Memory
	score float64
}

func (s *Stream) score(q []float32, now clock.Time) []scored {
	n := len(s.mems)
	rec, imp, rel := make([]float64, n), make([]float64, n), make([]float64, n)
	for i, m := range s.mems {
		hours := float64(now-m.LastAccess) / 60
		if hours < 0 {
			hours = 0
		}
		rec[i] = math.Pow(s.weights.Decay, hours)
		imp[i] = float64(m.Importance-1) / 9
		rel[i] = math.Max(0, float64(embed.Cosine(q, m.Embedding)))
	}
	// Recency and importance already live on a fixed 0–1 scale. Relevance
	// depends on the embedder (hashed vectors rarely exceed ~0.6 even for a
	// strong match), so it is min-max normalised per query as in the paper.
	normalise(rel)
	out := make([]scored, n)
	for i, m := range s.mems {
		out[i] = scored{m, s.weights.Recency*rec[i] + s.weights.Importance*imp[i] + s.weights.Relevance*rel[i]}
	}
	return out
}

func normalise(xs []float64) {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, x := range xs {
		lo, hi = math.Min(lo, x), math.Max(hi, x)
	}
	if hi <= lo {
		for i := range xs {
			xs[i] = 0
		}
		return
	}
	for i := range xs {
		xs[i] = (xs[i] - lo) / (hi - lo)
	}
}
