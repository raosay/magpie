package usage

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/sessions"
)

// qoderReply is a reply of qoderclicn 1.1.107's, from a real ~/.qoder-cn,
// its ids made up: input_tokens is its whole prompt (148183 = what it read
// from the cache, 147456, and the 727 it did not), and its
// context_usage_ratio says so — 148183 / 0.3704575 is the model's 400000.
// Its content is trimmed to the text it said.
const qoderReply = `{"type":"assistant","uuid":"8e31c0a4-5f7d-4b92-b6e3-2d9a1c7f5048","timestamp":%q,"message":{"id":"7c5b9d02-1a4e-4f38-9b70-6e2d8c3a5f91","type":"message","role":"assistant","model":"dfmodel","stop_reason":"end_turn","stop_sequence":null,"content":[{"type":"text","text":"好的"}],"usage":{"input_tokens":148183,"cache_creation_input_tokens":0,"cache_read_input_tokens":147456,"output_tokens":174,"server_tool_use":{"web_search_requests":0,"web_fetch_requests":0},"service_tier":"standard","cache_creation":{"ephemeral_1h_input_tokens":0,"ephemeral_5m_input_tokens":0},"inference_geo":"","iterations":[],"speed":"standard","request_id":"3d7e5a19-6c2b-4b04-8e7f-9a1c5d3b2e60","credits":0.2183436728,"original_credits":0.2183436728,"billable":true,"context_usage_ratio":0.3704575}},"parentUuid":"1b9c4e73-2d5a-4c86-9f01-8e3b6d2a4c75","isSidechain":false,"cwd":"/Users/me/proj","sessionId":%q,"userType":"external","entrypoint":"cli","version":"1.1.107"}`

// writeSessionFile puts lines in dir as a session file last written at mod.
func writeSessionFile(t *testing.T, dir, name string, mod time.Time, lines ...string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, dir} {
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

// A Qoder request's cache hit rate was ~49.9% for its 99.5%: Qoder's
// input_tokens is the whole prompt, and magpie's hit rate is the cache read
// over input plus cache read plus cache write, so the prompt was counted
// twice (qoder.go, ccTokens).
func TestQoderHitRateCountsThePromptOnce(t *testing.T) {
	for _, agent := range []string{"qoder", "qoder-cn"} {
		t.Run(agent, func(t *testing.T) {
			pageHome(t)
			now := holdClock(t, time.Date(2026, 12, 11, 20, 0, 0, 0, time.Local))
			const sid = "4f2a7c19-8d3b-4e61-9a52-7c4d1e8b3f27"
			at := now.Add(-2 * time.Hour).UTC()
			dir := filepath.Join(sessions.QoderDir(agent), "projects", "-Users-me-proj")
			writeSessionFile(t, dir, sid+".jsonl", now.Add(-time.Minute),
				fmt.Sprintf(`{"type":"user","message":{"role":"user","content":"继续"},"uuid":"1b9c4e73-2d5a-4c86-9f01-8e3b6d2a4c75","timestamp":%q,"parentUuid":null,"isSidechain":false,"cwd":"/Users/me/proj","sessionId":%q,"userType":"external","entrypoint":"cli","version":"1.1.107"}`,
					at.Add(-15*time.Second).Format(time.RFC3339Nano), sid),
				fmt.Sprintf(qoderReply, at.Format(time.RFC3339Nano), sid))
			sessions.Reset()

			p := QueryPage(Today, Filter{Agent: agent}, 0, 100)
			if p.Sum.Calls != 1 {
				t.Fatalf("%d calls, want its one", p.Sum.Calls)
			}
			if p.Sum.Input != 727 || p.Sum.CacheRead != 147456 || p.Sum.CacheWrite != 0 {
				t.Fatalf("in %d, cache read %d, cache write %d; want the 148183 prompt as 727 uncached and 147456 read", p.Sum.Input, p.Sum.CacheRead, p.Sum.CacheWrite)
			}
			if n := p.Sum.Input + p.Sum.CacheRead + p.Sum.CacheWrite; n != 148183 {
				t.Fatalf("the prompt counted %d tokens, want its own 148183 once", n)
			}
			h, ok := p.Sum.HitRate()
			if !ok {
				t.Fatal("no hit rate")
			}
			if want := 147456.0 / 148183; math.Abs(h-want) > 1e-9 {
				t.Fatalf("hit rate %v (%s), want %v (%s): the cache read over its whole prompt", h, HitPct(h), want, HitPct(want))
			}
			if got := HitPct(h); got != "99.5%" {
				t.Fatalf("cache hit rate %s, want 99.5%%", got)
			}
		})
	}
}

// Claude Code's input_tokens leaves out the cache, and its rows read as they
// did: the cache is taken out of Qoder's alone.
func TestClaudeHitRateKeepsItsOwnCounts(t *testing.T) {
	pageHome(t)
	now := holdClock(t, time.Date(2026, 12, 11, 20, 0, 0, 0, time.Local))
	const sid = "3c9a1f0e-5b2d-4e7a-8c6f-1d0e9b8a7c65"
	at := now.Add(-2 * time.Hour).UTC()
	dir := filepath.Join(sessions.ClaudeDir(), "projects", "-Users-me-proj")
	writeSessionFile(t, dir, sid+".jsonl", now.Add(-time.Minute),
		fmt.Sprintf(`{"type":"user","message":{"role":"user","content":"继续"},"uuid":"u1","timestamp":%q,"parentUuid":null,"isSidechain":false,"cwd":"/Users/me/proj","sessionId":%q,"userType":"external","entrypoint":"cli","version":"2.1.0"}`,
			at.Add(-15*time.Second).Format(time.RFC3339Nano), sid),
		fmt.Sprintf(`{"type":"assistant","uuid":"a1","timestamp":%q,"message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"好的"}],"usage":{"input_tokens":12,"output_tokens":1,"cache_read_input_tokens":554555,"cache_creation_input_tokens":0}},"parentUuid":"u1","isSidechain":false,"cwd":"/Users/me/proj","sessionId":%q,"userType":"external","entrypoint":"cli","version":"2.1.0"}`,
			at.Format(time.RFC3339Nano), sid))
	sessions.Reset()

	p := QueryPage(Today, Filter{}, 0, 100)
	if p.Sum.Input != 12 || p.Sum.CacheRead != 554555 {
		t.Fatalf("in %d, cache read %d; want Claude Code's own 12 and 554555", p.Sum.Input, p.Sum.CacheRead)
	}
	h, ok := p.Sum.HitRate()
	if want := 554555.0 / (12 + 554555); !ok || math.Abs(h-want) > 1e-9 {
		t.Fatalf("hit rate %v, want %v: Claude Code's input_tokens leaves the cache out, so it is not taken out again", h, want)
	}
}
