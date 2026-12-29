package eventlog

import (
	"encoding/json"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func n(v int64) *int64 { return &v }

func usageRec(in, out int64) UsageData {
	return UsageData{
		Source: "claude-code", Model: "m1", Session: "s1", Agent: "a1", AgentType: "reviewer",
		Tokens: UsageTokens{Input: n(in), Output: n(out)},
	}
}

// foldUsage folds a created event followed by one usage event per record.
func foldUsage(t *testing.T, recs ...UsageData) Task {
	t.Helper()
	log := []Event{createdEv(t)}
	for i, r := range recs {
		log = append(log, ev(t, i+2, KindUsage, r))
	}
	task, _, _, skipped := Fold(log)
	if skipped != 0 {
		t.Fatalf("skipped = %d", skipped)
	}
	return task
}

func wantUsage(t *testing.T, got []UsageData, want ...UsageData) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		t.Fatalf("usage = %s, want %s", g, w)
	}
}

func TestKnownKindUsage(t *testing.T) {
	if !KnownKind(KindUsage) {
		t.Fatal("usage must be a known kind")
	}
}

func TestUsageLaterReplacesEvenWhenLower(t *testing.T) {
	wantUsage(t, foldUsage(t, usageRec(10, 20), usageRec(3, 4)).Usage, usageRec(3, 4))
}

func TestUsageKeyPartsMakeSeparateRecords(t *testing.T) {
	for name, change := range map[string]func(*UsageData){
		"source":  func(d *UsageData) { d.Source = "codex" },
		"session": func(d *UsageData) { d.Session = "s2" },
		"agent":   func(d *UsageData) { d.Agent = "a2" },
		"model":   func(d *UsageData) { d.Model = "m2" },
	} {
		t.Run(name, func(t *testing.T) {
			other := usageRec(3, 4)
			change(&other)
			wantUsage(t, foldUsage(t, usageRec(1, 2), other).Usage, usageRec(1, 2), other)
		})
	}
}

func TestUsageMergeEitherOrder(t *testing.T) {
	for name, winnerSeq := range map[string]int{"later seq": 3, "equal seq, later id": 2} {
		t.Run(name, func(t *testing.T) {
			loser := ev(t, 2, KindUsage, usageRec(100, 200))
			winner := ev(t, winnerSeq, KindUsage, usageRec(1, 2))
			winner.ID = "01JD0000000000000000000009"
			winner.Time = t0.Add(-time.Hour)
			a := []Event{createdEv(t), loser}
			b := []Event{createdEv(t), winner}
			for _, log := range [][]Event{Merge(a, b), Merge(b, a)} {
				task, _, _, skipped := Fold(log)
				if skipped != 0 {
					t.Fatalf("skipped = %d", skipped)
				}
				wantUsage(t, task.Usage, usageRec(1, 2))
			}
		})
	}
}

func TestUsageInvalidSkipped(t *testing.T) {
	good := map[string]any{
		"source": "claude-code", "model": "m1", "session": "s1", "agent": "a1",
		"tokens": map[string]any{"input": 9, "output": 9},
	}
	// with returns good with one top-level or tokens member set, or removed.
	with := func(name string, inTokens, remove bool, v any) json.RawMessage {
		d := maps.Clone(good)
		m := d
		if inTokens {
			m = maps.Clone(good["tokens"].(map[string]any))
			d["tokens"] = m
		}
		if remove {
			delete(m, name)
		} else {
			m[name] = v
		}
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	bad := map[string]json.RawMessage{
		"reasoning above output": with("reasoning", true, false, 10),
		"fraction":               with("input", true, false, json.RawMessage("1.5")),
		"exponent":               with("output", true, false, json.RawMessage("1e3")),
		"string":                 with("cacheRead", true, false, "1"),
		"above int64":            with("input", true, false, json.RawMessage("9223372036854775808")),
	}
	for _, f := range []string{"source", "model", "session"} {
		bad[f+" left out"] = with(f, false, true, nil)
		bad[f+" null"] = with(f, false, false, nil)
		bad[f+" empty"] = with(f, false, false, "")
	}
	for _, f := range []string{"input", "output"} {
		bad[f+" left out"] = with(f, true, true, nil)
		bad[f+" null"] = with(f, true, false, nil)
	}
	for _, f := range []string{"input", "cacheRead", "cacheWrite", "cacheWrite5m", "cacheWrite1h", "output", "reasoning"} {
		bad[f+" negative"] = with(f, true, false, -1)
	}
	kept := usageRec(1, 2)
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			e := ev(t, 3, KindUsage, nil)
			e.Data = raw
			task, _, _, skipped := Fold([]Event{createdEv(t), ev(t, 2, KindUsage, kept), e})
			if skipped != 1 || task.Skipped != 1 {
				t.Fatalf("skipped = %d, task.Skipped = %d", skipped, task.Skipped)
			}
			wantUsage(t, task.Usage, kept)
			var d UsageData
			if json.Unmarshal(raw, &d) == nil && ValidUsage(d) {
				t.Errorf("ValidUsage(%s) = true", raw)
			}
		})
	}
	if !ValidUsage(kept) {
		t.Error("valid usage rejected")
	}
}

func TestUsageBeforeCreatedSkipped(t *testing.T) {
	created := createdEv(t)
	created.Seq = 2
	task, _, _, skipped := Fold([]Event{ev(t, 1, KindUsage, usageRec(9, 9)), created, ev(t, 3, KindUsage, usageRec(1, 2))})
	if skipped != 1 || task.Skipped != 1 {
		t.Fatalf("skipped = %d, task.Skipped = %d", skipped, task.Skipped)
	}
	wantUsage(t, task.Usage, usageRec(1, 2))
}

func TestUsageTotal(t *testing.T) {
	all := UsageTokens{
		Input: n(1), CacheRead: n(2), CacheWrite: n(4), CacheWrite5m: n(8),
		CacheWrite1h: n(16), Output: n(32), Reasoning: n(32),
	}
	for name, c := range map[string]struct {
		in   UsageTokens
		want int64
	}{
		"six without reasoning": {all, 63},
		"nil is 0":              {UsageTokens{Output: n(5)}, 5},
		"stops at largest":      {UsageTokens{Input: n(math.MaxInt64), Output: n(1)}, math.MaxInt64},
	} {
		if got := c.in.Total(); got != c.want {
			t.Errorf("%s: Total = %d, want %d", name, got, c.want)
		}
	}
}

func TestUsageChangesOnlyUsageAndUpdated(t *testing.T) {
	log := sampleLog(t)
	task, fs, ns, _ := Fold(log)
	raw, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"usage"`) {
		t.Fatalf("usage key without usage: %s", raw)
	}
	e := ev(t, len(log)+1, KindUsage, usageRec(1, 2))
	got, gotFs, gotNs, skipped := Fold(append(slices.Clone(log), e))
	if skipped != 0 || !got.Updated.Equal(e.Time) {
		t.Fatalf("skipped = %d, updated = %v", skipped, got.Updated)
	}
	wantUsage(t, got.Usage, usageRec(1, 2))
	got.Usage, got.Updated = nil, task.Updated
	if !reflect.DeepEqual(got, task) || !reflect.DeepEqual(gotFs, fs) || !reflect.DeepEqual(gotNs, ns) {
		t.Fatalf("usage changed something else: %+v", got)
	}
}

func TestUsageZeroStaysDistinctFromLeftOut(t *testing.T) {
	zero, out := usageRec(1, 2), usageRec(1, 2)
	zero.Tokens.CacheRead = n(0)
	out.Model = "m2"
	for _, d := range []UsageData{zero, out} {
		e, err := NewEvent(KindUsage, d)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := strings.Contains(string(e.Data), `"cacheRead":0`), d.Tokens.CacheRead != nil; got != want {
			t.Errorf("event data = %s", e.Data)
		}
	}
	task := foldUsage(t, zero, out)
	wantUsage(t, task.Usage, zero, out)
	raw, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	if c := strings.Count(string(raw), `"cacheRead"`); c != 1 {
		t.Fatalf("cacheRead appears %d times: %s", c, raw)
	}
}

func TestUsageOrderAndWholeReplacement(t *testing.T) {
	first, mid, last := usageRec(1, 1), usageRec(2, 2), usageRec(3, 3)
	first.Model, mid.Agent, last.Model = "m0", "", "m2"
	mid.Tokens.CacheRead = n(7)
	later := usageRec(4, 4)
	later.Agent, later.AgentType = "", ""
	task := foldUsage(t, first, mid, last, later)
	wantUsage(t, task.Usage, first, later, last)

	// An agent of "" is the same record as a left-out one.
	e := ev(t, 3, KindUsage, nil)
	e.Data = json.RawMessage(`{"source":"claude-code","model":"m1","session":"s1","agent":"","tokens":{"input":4,"output":4}}`)
	got, _, _, skipped := Fold([]Event{createdEv(t), ev(t, 2, KindUsage, later), e})
	if skipped != 0 {
		t.Fatalf("skipped = %d", skipped)
	}
	wantUsage(t, got.Usage, later)
}

func TestGoldenJSONUsage(t *testing.T) {
	zero, out := usageRec(8, 410), usageRec(5, 6)
	zero.Tokens.CacheRead = n(0)
	out.Agent, out.AgentType = "", ""
	created := goldenEvents(t)[KindCreated]
	created.Seq = 1
	log := []Event{created}
	for i, d := range []UsageData{zero, out} {
		e := goldenEvents(t)[KindUsage]
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		e.Seq, e.ID, e.Data = i+2, "01JD000000000000000000000"+string(rune('2'+i)), raw
		log = append(log, e)
	}
	task, _, _, skipped := Fold(log)
	if skipped != 0 {
		t.Fatalf("skipped = %d", skipped)
	}
	checkGolden(t, "task-usage", task)
}
