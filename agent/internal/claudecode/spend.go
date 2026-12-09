// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"encoding/json"
	"sync"
)

// What an answer cost, as Claude Code reports it on its result line (stream-json, the mode Orbit runs it in): its
// modelUsage, per model, has the tokens (input, output, read from and written to the cache) and costUSD, Claude
// Code's own estimate of the price (at list prices: not a bill; with a subscription nothing is charged per call).
// In a conversation that takes more than one question on standard input those are running totals of the process,
// so each answer's share is what grew since the answer before (spendRun). A conversation continued with --resume
// may start from the totals its transcript saved: its first answer's share can't be told and isn't given.

// Spend is one answer's share, per model as Claude Code names it.
type Spend struct {
	Known  bool // Claude Code reported it for this answer
	Models map[string]ModelSpend
}

// ModelSpend is one model's part.
type ModelSpend struct {
	In, Out, CacheRead, CacheWrite int64
	CostUSD                        float64
}

func (a ModelSpend) minus(b ModelSpend) ModelSpend {
	return ModelSpend{a.In - b.In, a.Out - b.Out, a.CacheRead - b.CacheRead, a.CacheWrite - b.CacheWrite, a.CostUSD - b.CostUSD}
}

func (a ModelSpend) negative() bool {
	return a.In < 0 || a.Out < 0 || a.CacheRead < 0 || a.CacheWrite < 0 || a.CostUSD < -1e-9
}

func (a ModelSpend) zero() bool { return a == ModelSpend{} }

// parseSpend is a result line's running totals (Known false: it has none).
func parseSpend(line []byte) Spend {
	var o struct {
		ModelUsage map[string]struct {
			InputTokens              int64   `json:"inputTokens"`
			OutputTokens             int64   `json:"outputTokens"`
			CacheReadInputTokens     int64   `json:"cacheReadInputTokens"`
			CacheCreationInputTokens int64   `json:"cacheCreationInputTokens"`
			CostUSD                  float64 `json:"costUSD"`
		} `json:"modelUsage"`
	}
	if json.Unmarshal(line, &o) != nil || o.ModelUsage == nil {
		return Spend{}
	}
	s := Spend{Known: true, Models: map[string]ModelSpend{}}
	for m, u := range o.ModelUsage {
		s.Models[m] = ModelSpend{u.InputTokens, u.OutputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens, u.CostUSD}
	}
	return s
}

// spendRun turns a process's running totals into each answer's share.
type spendRun struct {
	mu      sync.Mutex
	last    map[string]ModelSpend // the totals on the answer before
	answers int
	resumed bool // the process continues a conversation (Options.Resume)
}

// turn is r with its Spend made this answer's share.
func (s *spendRun) turn(r ResultInfo) ResultInfo {
	if !r.Spend.Known {
		return r
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	first := s.answers == 0
	s.answers++
	prev := s.last
	s.last = r.Spend.Models
	if first && s.resumed {
		r.Spend = Spend{}
		return r
	}
	share := Spend{Known: true, Models: map[string]ModelSpend{}}
	for m, cur := range r.Spend.Models {
		d := cur.minus(prev[m])
		if d.negative() { // the totals started again (a /clear): all of it is this answer's
			d = cur
		}
		if !d.zero() {
			share.Models[m] = d
		}
	}
	r.Spend = share
	return r
}
