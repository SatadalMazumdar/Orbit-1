// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"fmt"
	"testing"
)

// result is a result line as Claude Code 2.1 writes it in stream-json, with running totals in modelUsage.
func result(opusIn, opusOut int64, opusCost float64) []byte {
	return fmt.Appendf(nil, `{"type":"result","subtype":"success","is_error":false,"duration_ms":5023,"num_turns":3,`+
		`"result":"There is 1 .txt file.","session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","total_cost_usd":%g,`+
		`"usage":{"input_tokens":4,"cache_creation_input_tokens":20,"cache_read_input_tokens":100,"output_tokens":%d},`+
		`"modelUsage":{"claude-opus-4-5-20251101":{"inputTokens":%d,"outputTokens":%d,"cacheReadInputTokens":100,`+
		`"cacheCreationInputTokens":20,"webSearchRequests":0,"costUSD":%g,"contextWindow":200000},`+
		`"claude-haiku-4-5-20251001":{"inputTokens":50,"outputTokens":5,"cacheReadInputTokens":0,"cacheCreationInputTokens":0,`+
		`"webSearchRequests":0,"costUSD":0.0001,"contextWindow":200000}}}`, opusCost+0.0001, opusOut, opusIn, opusOut, opusCost)
}

func TestParseSpend(t *testing.T) {
	l, err := Parse(result(4, 30, 0.0024))
	if err != nil || l.Kind != Result {
		t.Fatalf("%v %+v", err, l)
	}
	sp := l.Result.Spend
	o := sp.Models["claude-opus-4-5-20251101"]
	if !sp.Known || len(sp.Models) != 2 || o.In != 4 || o.Out != 30 || o.CacheRead != 100 || o.CacheWrite != 20 || o.CostUSD != 0.0024 {
		t.Fatalf("spend %+v", sp)
	}
	// an older Claude Code, or an error result without it: not known
	l, _ = Parse([]byte(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.0024,"result":"hi"}`))
	if l.Result.Spend.Known {
		t.Fatalf("no modelUsage: %+v", l.Result.Spend)
	}
	if l, _ := Parse([]byte(`{"type":"result","modelUsage":{}}`)); !l.Result.Spend.Known || len(l.Result.Spend.Models) != 0 {
		t.Fatalf("nothing counted: %+v", l.Result.Spend)
	}
}

func turnOf(t *testing.T, s *spendRun, line []byte) Spend {
	t.Helper()
	l, err := Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	return s.turn(l.Result).Spend
}

// Each answer's share is what the running totals grew by since the answer before.
func TestSpendShares(t *testing.T) {
	var s spendRun
	first := turnOf(t, &s, result(4, 30, 0.002))
	if o := first.Models["claude-opus-4-5-20251101"]; !first.Known || o.Out != 30 || o.CostUSD != 0.002 || first.Models["claude-haiku-4-5-20251001"].In != 50 {
		t.Fatalf("first %+v", first)
	}
	second := turnOf(t, &s, result(10, 80, 0.005))
	o := second.Models["claude-opus-4-5-20251101"]
	if o.In != 6 || o.Out != 50 || o.CacheRead != 0 || o.CostUSD < 0.00299 || o.CostUSD > 0.00301 {
		t.Fatalf("second %+v", o)
	}
	if _, ok := second.Models["claude-haiku-4-5-20251001"]; ok {
		t.Fatalf("haiku didn't grow: %+v", second.Models)
	}
	// the totals started again (/clear): all of it is this answer's
	third := turnOf(t, &s, result(2, 7, 0.001))
	if o := third.Models["claude-opus-4-5-20251101"]; o.Out != 7 || o.In != 2 {
		t.Fatalf("after a reset %+v", o)
	}
	// a result without totals leaves them as they were
	if l, _ := Parse([]byte(`{"type":"result","result":"x"}`)); s.turn(l.Result).Spend.Known {
		t.Fatal("known without modelUsage")
	}
}

func TestSpendResumedFirstUnknown(t *testing.T) {
	s := spendRun{resumed: true}
	if sp := turnOf(t, &s, result(400, 3000, 0.9)); sp.Known {
		t.Fatalf("a resumed conversation's first answer: %+v", sp)
	}
	if o := turnOf(t, &s, result(410, 3050, 0.95)).Models["claude-opus-4-5-20251101"]; o.Out != 50 || o.In != 10 {
		t.Fatalf("its second %+v", o)
	}
}
