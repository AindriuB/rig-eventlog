package eventlog

import (
	"reflect"
	"testing"
)

func createdEv(t *testing.T) Event {
	return ev(t, 1, KindCreated, CreatedData{Short: "t-1", Slug: "x", Workflow: WorkflowRef{Name: "w", Version: 1}, State: "planned"})
}

func TestKnownKindEvalClaim(t *testing.T) {
	if !KnownKind(KindEval) || !KnownKind(KindClaim) {
		t.Fatal("eval and claim must be known kinds")
	}
}

func TestEvalFolds(t *testing.T) {
	want := EvalData{
		ID: "E1", Short: "e-1", Stage: "verify", Verdict: "pass", Sha: "abc",
		Repo: "r", Base: "b", Mode: "m", Range: "b..abc", Spec: "s", Run: "run1",
		Criteria: map[string]string{"AC1": "pass"},
		Flakes:   []Flake{{Test: "T", Disposition: "known"}},
		Skips:    []Skip{{Reason: "slow", Count: 2}},
		Evidence: []string{"log.txt"}, Claim: "C1",
	}
	task, _, _, skipped := Fold([]Event{createdEv(t), ev(t, 2, KindEval, want)})
	if skipped != 0 || len(task.Evals) != 1 {
		t.Fatalf("skipped=%d evals=%d", skipped, len(task.Evals))
	}
	got := task.Evals[0]
	if !reflect.DeepEqual(got.EvalData, want) || got.Actor != "andrew" || got.Task != task.ID || got.Created.IsZero() {
		t.Fatalf("got %+v", got)
	}
}

func TestEvalRejected(t *testing.T) {
	ok := EvalData{ID: "E1", Stage: "s", Verdict: "pass", Sha: "a"}
	for name, bad := range map[string]EvalData{
		"id":      {Stage: "s", Verdict: "pass", Sha: "a"},
		"stage":   {ID: "E2", Verdict: "pass", Sha: "a"},
		"verdict": {ID: "E2", Stage: "s", Sha: "a"},
		"sha":     {ID: "E2", Stage: "s", Verdict: "pass"},
		"repeat":  ok,
	} {
		task, _, _, skipped := Fold([]Event{createdEv(t), ev(t, 2, KindEval, ok), ev(t, 3, KindEval, bad)})
		if skipped != 1 || len(task.Evals) != 1 || task.Skipped != 1 {
			t.Errorf("%s: skipped=%d evals=%d", name, skipped, len(task.Evals))
		}
	}
}

func TestShaOnFindingAndNote(t *testing.T) {
	_, fs, ns, _ := Fold([]Event{
		createdEv(t),
		ev(t, 2, KindFinding, FindingData{ID: "F1", Short: "f-1", Severity: "P2", Key: "k", Summary: "s", Sha: "abc"}),
		ev(t, 3, KindNote, NoteData{ID: "N1", Short: "n-1", Kind: "k", Text: "t", Sha: "def"}),
	})
	if fs[0].Sha != "abc" || ns[0].Sha != "def" {
		t.Fatalf("%+v %+v", fs[0], ns[0])
	}
}

func TestReasonAndClaimChangeNothing(t *testing.T) {
	base := []Event{createdEv(t), ev(t, 2, KindCount, CountData{Counter: "rounds", By: 1}),
		ev(t, 3, KindTransition, TransitionData{From: "planned", To: "implementing"})}
	extra := []Event{createdEv(t), ev(t, 2, KindCount, CountData{Counter: "rounds", By: 1, Reason: "r", Claim: "C1"}),
		ev(t, 3, KindTransition, TransitionData{From: "planned", To: "implementing", Claim: "C1"})}
	a, _, _, sa := Fold(base)
	b, _, _, sb := Fold(extra)
	if sa != 0 || sb != 0 || !reflect.DeepEqual(a, b) {
		t.Fatalf("%+v vs %+v", a, b)
	}
}
