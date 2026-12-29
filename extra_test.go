package eventlog

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func TestKnownKind(t *testing.T) {
	for _, k := range []string{
		KindCreated, KindTransition, KindField, KindCount, KindFinding, KindFindingStatus,
		KindNote, KindParent, KindExternal, KindTrackerSync, KindTrackerReport, KindTrackerPush,
	} {
		if !KnownKind(k) {
			t.Errorf("KnownKind(%q) = false", k)
		}
	}
	for _, k := range []string{"", "x-unknown", "Created"} {
		if KnownKind(k) {
			t.Errorf("KnownKind(%q) = true", k)
		}
	}
}

func TestValidStatus(t *testing.T) {
	for _, s := range []string{StatusOpen, StatusFixed, StatusWontfix, StatusDeferred} {
		if !ValidStatus(s) {
			t.Errorf("ValidStatus(%q) = false", s)
		}
	}
	for _, s := range []string{"", "closed", "OPEN"} {
		if ValidStatus(s) {
			t.Errorf("ValidStatus(%q) = true", s)
		}
	}
}

func TestValidReport(t *testing.T) {
	st := &ReportStatus{From: "a", To: "b"}
	if !ValidReport(TrackerReportData{Kind: "github", Key: "1", Status: st}) {
		t.Error("report with status rejected")
	}
	if !ValidReport(TrackerReportData{Kind: "github", Key: "1", Comment: &ReportComment{}}) {
		t.Error("report with comment rejected")
	}
	for _, d := range []TrackerReportData{
		{Key: "1", Status: st}, {Kind: "github", Status: st}, {Kind: "github", Key: "1"},
	} {
		if ValidReport(d) {
			t.Errorf("ValidReport(%+v) = true", d)
		}
	}
}

func TestValidPush(t *testing.T) {
	if !ValidPush(TrackerPushData{Marker: "m", Kind: "github"}) {
		t.Error("valid push rejected")
	}
	for _, d := range []TrackerPushData{{Marker: "m"}, {Kind: "github"}, {}} {
		if ValidPush(d) {
			t.Errorf("ValidPush(%+v) = true", d)
		}
	}
}

func TestFindFinding(t *testing.T) {
	fs := []Finding{{ID: "F1", Short: "f-1"}, {ID: "F2", Short: "f-2"}}
	for ref, want := range map[string]int{"F1": 0, "f-2": 1, "F2": 1, "nope": -1, "": -1} {
		if got := FindFinding(fs, ref); got != want {
			t.Errorf("FindFinding(%q) = %d, want %d", ref, got, want)
		}
	}
}

func TestNewEvent(t *testing.T) {
	e, err := NewEvent(KindCount, CountData{Counter: "round", By: 1})
	if err != nil || e.Kind != KindCount || string(e.Data) != `{"counter":"round","by":1}` {
		t.Fatalf("got %+v, %v", e, err)
	}
	if _, err := NewEvent(KindField, FieldData{Name: "x", Value: make(chan int)}); err == nil {
		t.Fatal("unmarshallable payload accepted")
	}
}

// goldenEvents is a fully populated event of every kind.
func goldenEvents(t *testing.T) map[string]Event {
	t.Helper()
	at := time.Date(2026, 11, 22, 10, 30, 0, 0, time.UTC)
	ext := ExternalData{
		Kind: "github", Host: "github.com", Project: "o/r", Key: "7", URL: "https://github.com/o/r/issues/7",
		Type: "issue", Owned: []string{"title", "body"}, ParentKey: "3",
	}
	snap := TrackerSyncData{At: at, Rev: "r1", Values: map[string]any{"title": "T"}}
	payloads := map[string]any{
		KindCreated: CreatedData{
			Short: "t-0001", Slug: "add-parser", Title: "Add parser", Body: "body", Branch: "task/t-0001",
			Fields: map[string]any{"size": "s"}, Workflow: WorkflowRef{Name: "basic", Version: 1},
			State: "todo", Parent: "P1", External: &ext, Snapshot: &snap,
		},
		KindTransition: TransitionData{From: "doing", To: "review", Sha: "abc", PR: 12, Reason: "why"},
		KindField:      FieldData{Name: "owner", Value: "andrew"},
		KindCount:      CountData{Counter: "round", By: 2},
		KindFinding: FindingData{
			ID: "F1", Short: "f-0001", Severity: "high", Key: "high|a.go|x", Summary: "x",
			Path: "a.go:3", Fields: map[string]any{"k": "v"},
		},
		KindFindingStatus: FindingStatusData{Finding: "F1", Status: StatusFixed},
		KindNote:          NoteData{ID: "N1", Short: "n-0001", Kind: "decision", Text: "keep it"},
		KindParent:        ParentData{Task: "P1"},
		KindExternal:      ext,
		KindTrackerSync:   snap,
		KindTrackerReport: TrackerReportData{
			Kind: "github", Key: "7", At: at,
			Status:  &ReportStatus{From: "open", To: "closed", Asked: "close"},
			Comment: &ReportComment{Kind: "pr", ID: "c1", Digest: "deadbeef"},
		},
		KindTrackerPush: TrackerPushData{Marker: "m", Kind: "github", Host: "github.com", Project: "o/r"},
		KindEval: EvalData{
			ID: "E1", Short: "e-0001", Stage: "review", Verdict: "pass", Sha: "abc", Repo: "r", Base: "main",
			Mode: "full", Range: "main..abc", Spec: "spec.md", Run: "run-1",
			Criteria: map[string]string{"AC1": "met"},
			Flakes:   []Flake{{Test: "TestX", Disposition: "known"}},
			Skips:    []Skip{{Reason: "slow", Count: 2}},
			Evidence: []string{"log.txt"}, Claim: "C1",
		},
		KindClaim: ClaimData{Action: ClaimActionTakeOver, ID: "C2", Holder: "h1", Prev: "C1", Sha: "abc", Reason: "stale"},
		KindUsage: UsageData{
			Source: "claude-code", Model: "claude-sonnet-5-6", Session: "s1", Agent: "a1", AgentType: "code-reviewer",
			Tokens: UsageTokens{
				Input: n(8), CacheRead: n(11571), CacheWrite: n(3), CacheWrite5m: n(6687), CacheWrite1h: n(2),
				Output: n(410), Reasoning: n(100),
			},
		},
	}
	out := map[string]Event{}
	for kind, p := range payloads {
		e, err := NewEvent(kind, p)
		if err != nil {
			t.Fatal(err)
		}
		e.V, e.ID, e.Seq, e.Time, e.Actor = Version, "01JD0000000000000000000001", 3, at, "andrew"
		e.Cause = &Cause{Event: "01JD0000000000000000000000", Hook: "on-review", Depth: 1}
		e.Once = "once-1"
		out[kind] = e
	}
	return out
}

func checkGolden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", name+".json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s: JSON differs from golden\n got: %s\nwant: %s", name, got, want)
	}
}

func TestGoldenJSON(t *testing.T) {
	events := goldenEvents(t)
	if len(events) != 15 {
		t.Fatalf("%d kinds, want 15", len(events))
	}
	for kind, e := range events {
		t.Run("event-"+kind, func(t *testing.T) { checkGolden(t, "event-"+kind, e) })
	}
	// Fold a log of them for the Task, Finding and Note.
	log := []Event{events[KindCreated]}
	for i, kind := range []string{KindTransition, KindCount, KindFinding, KindNote, KindTrackerSync} {
		e := events[kind]
		e.Seq, e.ID = i+4, "01JD000000000000000000000"+string(rune('2'+i))
		log = append(log, e)
	}
	log[0].Seq = 1
	task, findings, notes, skipped := Fold(log)
	if skipped != 0 || len(findings) != 1 || len(notes) != 1 {
		t.Fatalf("fold: skipped %d, %d findings, %d notes", skipped, len(findings), len(notes))
	}
	t.Run("task", func(t *testing.T) { checkGolden(t, "task", task) })
	t.Run("finding", func(t *testing.T) { checkGolden(t, "finding", findings[0]) })
	t.Run("note", func(t *testing.T) { checkGolden(t, "note", notes[0]) })
}

// goldenEventsV6 pins the optional fields added to existing kinds after the first wire format.
func goldenEventsV6(t *testing.T) map[string]Event {
	t.Helper()
	at := time.Date(2026, 11, 22, 10, 30, 0, 0, time.UTC)
	payloads := map[string]any{
		KindTransition: TransitionData{From: "doing", To: "review", Sha: "abc", PR: 12, Reason: "why", Claim: "C1"},
		KindCount:      CountData{Counter: "round", By: 2, Reason: "again", Claim: "C1"},
		KindFinding: FindingData{
			ID: "F1", Short: "f-0001", Severity: "high", Key: "high|a.go|x", Summary: "x",
			Path: "a.go:3", Fields: map[string]any{"k": "v"}, Sha: "abc",
		},
		KindNote:             NoteData{ID: "N1", Short: "n-0001", Kind: "decision", Text: "keep it", Sha: "abc"},
		KindClaim + "-first": ClaimData{Action: ClaimActionClaim, ID: "C1", Holder: "h0"},
	}
	out := map[string]Event{}
	for name, p := range payloads {
		kind := strings.TrimSuffix(name, "-first")
		e, err := NewEvent(kind, p)
		if err != nil {
			t.Fatal(err)
		}
		e.V, e.ID, e.Seq, e.Time, e.Actor = Version, "01JD0000000000000000000001", 3, at, "andrew"
		out[name] = e
	}
	return out
}

func TestGoldenJSONV6(t *testing.T) {
	events := goldenEventsV6(t)
	for _, kind := range []string{KindTransition, KindCount, KindFinding, KindNote} {
		t.Run("event-"+kind+"-v6", func(t *testing.T) { checkGolden(t, "event-"+kind+"-v6", events[kind]) })
	}
	// Fold evals, claims and the sha-carrying findings and notes.
	base := goldenEvents(t)
	log := []Event{base[KindCreated], events[KindClaim+"-first"], events[KindTransition], events[KindCount],
		events[KindFinding], events[KindNote], base[KindTrackerSync], base[KindEval], base[KindClaim]}
	for i := range log {
		log[i].Seq = i + 1
		log[i].ID = "01JD00000000000000000000" + string(rune('A'+i)) + "0"
	}
	task, findings, notes, skipped := Fold(log)
	if skipped != 0 || len(findings) != 1 || len(notes) != 1 {
		t.Fatalf("fold: skipped %d, %d findings, %d notes", skipped, len(findings), len(notes))
	}
	t.Run("task", func(t *testing.T) { checkGolden(t, "task-v6", task) })
	t.Run("finding", func(t *testing.T) { checkGolden(t, "finding-v6", findings[0]) })
	t.Run("note", func(t *testing.T) { checkGolden(t, "note-v6", notes[0]) })
}
