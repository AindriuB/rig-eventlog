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

// v6 marks golden entries for fields added after the first wire format.
const v6 = "-v6"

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
	for _, k := range []string{"", "usage", "Created"} {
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
		// The "-v6" entries pin the optional fields added to existing kinds.
		KindTransition + v6: TransitionData{From: "doing", To: "review", Sha: "abc", PR: 12, Reason: "why", Claim: "C1"},
		KindCount + v6:      CountData{Counter: "round", By: 2, Reason: "again", Claim: "C1"},
		KindFinding + v6: FindingData{
			ID: "F1", Short: "f-0001", Severity: "high", Key: "high|a.go|x", Summary: "x",
			Path: "a.go:3", Fields: map[string]any{"k": "v"}, Sha: "abc",
		},
		KindNote + v6: NoteData{ID: "N1", Short: "n-0001", Kind: "decision", Text: "keep it", Sha: "abc"},
	}
	out := map[string]Event{}
	for name, p := range payloads {
		kind := strings.TrimSuffix(name, v6)
		e, err := NewEvent(kind, p)
		if err != nil {
			t.Fatal(err)
		}
		e.V, e.ID, e.Seq, e.Time, e.Actor = Version, "01JD0000000000000000000001", 3, at, "andrew"
		e.Cause = &Cause{Event: "01JD0000000000000000000000", Hook: "on-review", Depth: 1}
		e.Once = "once-1"
		out[name] = e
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
	kinds := 0
	for name := range events {
		if !strings.HasSuffix(name, v6) {
			kinds++
		}
	}
	if kinds != 14 {
		t.Fatalf("%d kinds, want 14", kinds)
	}
	for name, e := range events {
		t.Run("event-"+name, func(t *testing.T) { checkGolden(t, "event-"+name, e) })
	}
	// Fold a log of the original payloads for the Task, Finding and Note.
	log := goldenLog(t, events, KindCreated, KindTransition, KindCount, KindFinding, KindNote, KindTrackerSync)
	task, findings, notes, skipped := Fold(log)
	if skipped != 0 || len(findings) != 1 || len(notes) != 1 {
		t.Fatalf("fold: skipped %d, %d findings, %d notes", skipped, len(findings), len(notes))
	}
	t.Run("task", func(t *testing.T) { checkGolden(t, "task", task) })
	t.Run("finding", func(t *testing.T) { checkGolden(t, "finding", findings[0]) })
	t.Run("note", func(t *testing.T) { checkGolden(t, "note", notes[0]) })

	// Fold evals, claims and the sha-carrying findings and notes.
	first, err := NewEvent(KindClaim, ClaimData{Action: ClaimActionClaim, ID: "C1", Holder: "h0"})
	if err != nil {
		t.Fatal(err)
	}
	first.V, first.ID, first.Time, first.Actor = Version, "01JD0000000000000000000009", events[KindCreated].Time, "andrew"
	events["claim-first"] = first
	log = goldenLog(t, events, KindCreated, "claim-first", KindTransition+v6, KindCount+v6,
		KindFinding+v6, KindNote+v6, KindTrackerSync, KindEval, KindClaim)
	task, findings, notes, skipped = Fold(log)
	if skipped != 0 || len(findings) != 1 || len(notes) != 1 {
		t.Fatalf("fold v6: skipped %d, %d findings, %d notes", skipped, len(findings), len(notes))
	}
	t.Run("task-v6", func(t *testing.T) { checkGolden(t, "task-v6", task) })
	t.Run("finding-v6", func(t *testing.T) { checkGolden(t, "finding-v6", findings[0]) })
	t.Run("note-v6", func(t *testing.T) { checkGolden(t, "note-v6", notes[0]) })
}

// goldenLog numbers the named events into a log in order.
func goldenLog(t *testing.T, events map[string]Event, names ...string) []Event {
	t.Helper()
	var log []Event
	for i, name := range names {
		e := events[name]
		e.Seq = i + 1
		if i > 0 {
			e.ID = "01JD000000000000000000000" + string(rune('1'+i))
		}
		log = append(log, e)
	}
	return log
}
