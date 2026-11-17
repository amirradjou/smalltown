// Package record makes runs reproducible: a Recorder writes every model call
// (request, response) to a JSONL stream, and a Replayer answers the same
// requests from that stream without calling a model. Entries are matched by
// request hash rather than by position so replay tolerates concurrency.
package record

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/amirradjou/smalltown/internal/llm"
)

// Entry is one recorded call.
type Entry struct {
	Seq      int          `json:"seq"`
	Hash     string       `json:"hash"`
	Request  llm.Request  `json:"request"`
	Response llm.Response `json:"response"`
}

// Recorder wraps a Client and appends every successful call to w.
type Recorder struct {
	Client llm.Client
	mu     sync.Mutex
	w      io.Writer
	seq    int
}

// NewRecorder wraps c, recording to w.
func NewRecorder(c llm.Client, w io.Writer) *Recorder { return &Recorder{Client: c, w: w} }

// NewRecorderAt is NewRecorder with sequence numbers continuing after seq,
// for appending to an existing recording.
func NewRecorderAt(c llm.Client, w io.Writer, seq int) *Recorder {
	return &Recorder{Client: c, w: w, seq: seq}
}

// Complete implements llm.Client.
func (r *Recorder) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	resp, err := r.Client.Complete(ctx, req)
	if err != nil {
		return resp, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	b, err := json.Marshal(Entry{Seq: r.seq, Hash: req.Hash(), Request: req, Response: resp})
	if err != nil {
		return resp, err
	}
	if _, err := r.w.Write(append(b, '\n')); err != nil {
		return resp, fmt.Errorf("record: %w", err)
	}
	return resp, nil
}

// ErrDiverged is returned when a replayed run asks for a call that was not
// recorded: the simulation no longer produces the same requests.
var ErrDiverged = errors.New("replay: request not in recording (run diverged)")

// Replayer answers requests from a recording.
type Replayer struct {
	mu      sync.Mutex
	queues  map[string][]Entry
	total   int
	served  int
	Verbose func(Entry)
}

// NewReplayer reads a JSONL recording.
func NewReplayer(r io.Reader) (*Replayer, error) {
	p := &Replayer{queues: map[string][]Entry{}}
	dec := json.NewDecoder(r)
	for {
		var e Entry
		if err := dec.Decode(&e); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("replay: entry %d: %w", p.total+1, err)
		}
		p.queues[e.Hash] = append(p.queues[e.Hash], e)
		p.total++
	}
	return p, nil
}

// Complete implements llm.Client. It never calls a model; usage is reported as
// zero so replays are visibly free.
func (p *Replayer) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	h := req.Hash()
	p.mu.Lock()
	defer p.mu.Unlock()
	q := p.queues[h]
	if len(q) == 0 {
		return llm.Response{}, fmt.Errorf("%w: call %d, hash %s, system %q", ErrDiverged, p.served+1, h, truncate(req.System))
	}
	e := q[0]
	p.queues[h] = q[1:]
	p.served++
	if p.Verbose != nil {
		p.Verbose(e)
	}
	resp := e.Response
	resp.Usage = llm.Usage{}
	return resp, nil
}

// Remaining reports how many recorded calls have not been replayed.
func (p *Replayer) Remaining() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.total - p.served
}

func truncate(s string) string {
	if len(s) > 60 {
		return s[:57] + "..."
	}
	return s
}

// Resumer replays a recording and, once every recorded call has been served,
// forwards new requests to a live client. A miss while recorded calls remain
// is still ErrDiverged: resuming must reproduce the original run first.
type Resumer struct {
	Replayer *Replayer
	Live     llm.Client
}

// NewResumer reads the recording from r and continues with live.
func NewResumer(r io.Reader, live llm.Client) (*Resumer, error) {
	rp, err := NewReplayer(r)
	if err != nil {
		return nil, err
	}
	return &Resumer{Replayer: rp, Live: live}, nil
}

// Complete implements llm.Client.
func (r *Resumer) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	if r.Replayer.Remaining() == 0 {
		return r.Live.Complete(ctx, req)
	}
	return r.Replayer.Complete(ctx, req)
}

// Replayed reports how many calls the recording held.
func (r *Resumer) Replayed() int { return r.Replayer.total }
