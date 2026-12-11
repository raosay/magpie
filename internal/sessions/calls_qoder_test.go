package sessions

import (
	"path/filepath"
	"testing"
	"time"
)

// Qoder's and Qoder CN's own calls reach the usage ledger (eating_dream on
// X: Qoder's sessions were on the Sessions page and nowhere in Usage). The
// files in testdata/qoder-1.1.89 are lines as qodercli 1.1.89 writes them
// (its transcript writer, Xj and vUl, read from the npm bundle; the ids are
// made up): its own model is "auto", and a reply's usage has every count 0
// with what it cost in Qoder's credits, as QODER_EXPOSE_TOKEN_USAGE unset
// leaves it. A reply whose usage named no credits is written with none at
// all, and is no call here. The fixture in testdata/qoder, with counts, is
// what a model of the user's own writes.
func TestQoderCalls(t *testing.T) {
	home := setupAgents(t)
	copyTree(t, "testdata/qoder-1.1.89/qoder", filepath.Join(home, ".qoder"))
	copyTree(t, "testdata/qoder-1.1.89/qoder-cn", filepath.Join(home, ".qoder-cn"))
	const qoderAuto, qoderCNAuto = "5f0c9a3e-2b7d-4c1a-9e8f-3a6b1d2c4e51", "7a2e4c6b-8d1f-4a3e-b5c7-9e0d2f4a6b83"
	got := map[string][]Call{}
	for _, c := range Calls(time.Time{}) {
		if c.Agent == "qoder" || c.Agent == "qoder-cn" {
			got[c.Agent+" "+c.Session] = append(got[c.Agent+" "+c.Session], c)
		}
	}
	at := func(s string) time.Time {
		v, _ := time.Parse(time.RFC3339Nano, s)
		return v
	}
	for _, w := range []struct {
		key     string
		msgs    []string
		times   []string
		credits []float64
	}{
		// newest first
		{"qoder " + qoderAuto, []string{"msg_q2", "msg_q1"}, []string{"2026-11-15T08:12:09.330Z", "2026-11-15T08:12:05.871Z"}, []float64{0.18, 0.42}},
		{"qoder-cn " + qoderCNAuto, []string{"msg_c1"}, []string{"2026-11-15T09:00:03.250Z"}, []float64{1.5}},
	} {
		cs := got[w.key]
		if len(cs) != len(w.msgs) {
			t.Fatalf("%s: want %d calls, got %d: %+v", w.key, len(w.msgs), len(cs), cs)
		}
		for i, c := range cs {
			if c.Msg != w.msgs[i] || !c.Time.Equal(at(w.times[i])) || c.Model != "auto" || c.Tokens != (Tokens{}) || c.Credits == nil || *c.Credits != w.credits[i] {
				t.Fatalf("%s call %d: %+v (credits %v)", w.key, i, c, c.Credits)
			}
		}
	}
	// a model of the user's own, its counts written: Qoder's subagent's
	// reply is a call too
	var tokens Tokens
	for _, c := range got["qoder "+qoderID] {
		tokens.Input += c.Input
		tokens.Output += c.Output
		tokens.CacheRead += c.CacheRead
		if c.Model != "qwen3-coder-plus" || c.Credits != nil {
			t.Fatalf("qoder %s: %+v", qoderID, c)
		}
	}
	if tokens.Input == 0 || tokens.Output == 0 {
		t.Fatalf("qoder %s: no tokens read from its counts: %+v", qoderID, got["qoder "+qoderID])
	}
}

// The reply's whole prompt is 148183, of which it read 147456 from the
// cache: a call's Input is the 727 it did not, so the prompt is counted
// once and its hit rate is Qoder's own 99.5%, not the 49.9% a prompt
// counted twice gives (ccTokens, qoder.go).
func TestQoderInputIsItsWholePrompt(t *testing.T) {
	setupAgents(t)
	got := map[string]Call{}
	for _, c := range Calls(time.Time{}) {
		if qoderAgent(c.Agent) {
			got[c.Agent+" "+c.Msg] = c
		}
	}
	for _, w := range []struct{ agent, main, sub string }{
		{"qoder", "qm1", "qm2"},
		{"qoder-cn", "qcm1", "qcm2"},
	} {
		c, ok := got[w.agent+" "+w.main]
		if !ok {
			t.Fatalf("%s: the reply of its own model is no call: %+v", w.agent, got)
		}
		if want := (Tokens{Input: 727, Output: 174, CacheRead: 147456}); c.Tokens != want {
			t.Fatalf("%s: tokens %+v, want %+v", w.agent, c.Tokens, want)
		}
		if n := c.Input + c.CacheRead + c.CacheWrite; n != 148183 {
			t.Fatalf("%s: the prompt counted %d tokens, want its own 148183 once", w.agent, n)
		}
		// its subagent's reply, of no cache, is unchanged
		if s := got[w.agent+" "+w.sub]; s.Input != 5 || s.CacheRead != 0 {
			t.Fatalf("%s: the subagent's reply %+v", w.agent, s)
		}
	}
}

// Qoder's counts are the whole prompt; Claude Code's are not. A record
// saying it read more from the cache than its prompt held has no uncached
// part to count, and is never a negative one.
func TestPromptInputOfEachAgent(t *testing.T) {
	for _, c := range []struct {
		agent                string
		in, out, read, write int
		want                 Tokens
	}{
		// Qoder and Qoder CN, one build: 40 is its whole prompt, 300 of it read
		// from the cache — more than the 40, which no real record does
		{"qoder", 40, 25, 300, 0, Tokens{Output: 25, CacheRead: 300}},
		{"qoder-cn", 40, 25, 300, 0, Tokens{Output: 25, CacheRead: 300}},
		{"qoder-cn", 148183, 174, 147456, 0, Tokens{Input: 727, Output: 174, CacheRead: 147456}},
		// Claude Code's own, as its files say it
		{"claude", 12, 1, 554555, 0, Tokens{Input: 12, Output: 1, CacheRead: 554555}},
		{"claude", 10, 2, 30, 3000, Tokens{Input: 10, Output: 2, CacheRead: 30, CacheWrite: 3000}},
	} {
		if got := ccTokens(c.agent, c.in, c.out, c.read, c.write, nil); got != c.want {
			t.Errorf("%s: %d in, %d out, %d read, %d written = %+v, want %+v", c.agent, c.in, c.out, c.read, c.write, got, c.want)
		}
	}
}

// A count that isn't a number loses only itself, not the reply's line.
func TestQoderCreditsOfAnotherType(t *testing.T) {
	var l ccCall
	if err := ccDecode([]byte(`{"type":"assistant","timestamp":"2026-11-15T08:12:05.871Z","message":{"id":"m","model":"auto","content":[],"usage":{"input_tokens":3,"credits":"0.4"}}}`), &l); err != nil {
		t.Fatal(err)
	}
	if l.Message.Usage == nil || l.Message.Usage.Input != 3 || l.Message.Usage.Credits.Set {
		t.Fatalf("%+v", l.Message.Usage)
	}
}
