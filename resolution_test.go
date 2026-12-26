package eventlog

import (
	"reflect"
	"testing"
	"time"
)

// statusEv builds a status event for F1 by actor.
func statusEv(t *testing.T, seq int, actor string, d FindingStatusData) Event {
	t.Helper()
	d.Finding = "F1"
	e := ev(t, seq, KindFindingStatus, d)
	e.Actor = actor
	return e
}

func findingLog(t *testing.T, events ...Event) []Event {
	t.Helper()
	log := []Event{
		ev(t, 1, KindCreated, CreatedData{Short: "t-0001", Slug: "s", State: "todo"}),
		ev(t, 2, KindFinding, FindingData{ID: "F1", Short: "f-0001", Severity: "high", Summary: "x"}),
	}
	return append(log, events...)
}

func at(seq int) time.Time { return t0.Add(time.Duration(seq) * time.Minute) }

type foldWant struct {
	status     string
	resolution *Resolution
	updated    time.Time
}

func checkFinding(t *testing.T, log []Event, want foldWant) {
	t.Helper()
	_, findings, _, skipped := Fold(log)
	if skipped != 0 || len(findings) != 1 {
		t.Fatalf("skipped %d, %d findings", skipped, len(findings))
	}
	f := findings[0]
	if f.Status != want.status || !f.Updated.Equal(want.updated) {
		t.Errorf("status %q updated %v, want %q %v", f.Status, f.Updated, want.status, want.updated)
	}
	if !reflect.DeepEqual(f.Resolution, want.resolution) {
		t.Errorf("resolution = %+v, want %+v", f.Resolution, want.resolution)
	}
	if (f.Closing == nil) != (want.status == StatusOpen) {
		t.Errorf("closing = %+v on a %s finding", f.Closing, f.Status)
	}
}

func TestResolutionFoldTable(t *testing.T) {
	closeID := ev(t, 3, KindNote, nil).ID
	full := FindingStatusData{Status: StatusFixed, Sha: "abc", Reason: "why"}
	closed := &Resolution{Sha: "abc", Reason: "why", Actor: "ann", At: at(3)}
	tests := []struct {
		name   string
		events []Event
		want   foldWant
	}{
		{"close with evidence", []Event{
			statusEv(t, 3, "ann", full),
		}, foldWant{StatusFixed, closed, at(3)}},
		{"bare close changing status", []Event{
			statusEv(t, 3, "ann", full),
			statusEv(t, 4, "bob", FindingStatusData{Status: StatusWontfix}),
		}, foldWant{StatusWontfix, nil, at(4)}},
		{"bare close repeating status", []Event{
			statusEv(t, 3, "ann", full),
			statusEv(t, 4, "bob", FindingStatusData{Status: StatusFixed}),
		}, foldWant{StatusFixed, closed, at(4)}},
		{"open", []Event{
			statusEv(t, 3, "ann", full),
			statusEv(t, 4, "bob", FindingStatusData{Status: StatusOpen, Reason: "not fixed"}),
		}, foldWant{StatusOpen, nil, at(4)}},
		{"amends the current close", []Event{
			statusEv(t, 3, "ann", full),
			statusEv(t, 4, "bob", FindingStatusData{Status: StatusFixed, Reason: "and a test", Amends: closeID}),
		}, foldWant{StatusFixed, &Resolution{
			Sha: "abc", Reason: "and a test", Actor: "ann", At: at(3),
			Amended: &Amended{Actor: "bob", At: at(4)},
		}, at(4)}},
		{"amends anything else", []Event{
			statusEv(t, 3, "ann", full),
			statusEv(t, 4, "bob", FindingStatusData{Status: StatusFixed, Reason: "no", Amends: "nope"}),
			statusEv(t, 5, "bob", FindingStatusData{Status: StatusWontfix, Reason: "no", Amends: closeID}),
		}, foldWant{StatusFixed, closed, at(3)}},
		{"empty amendment of a bare close", []Event{
			statusEv(t, 3, "ann", FindingStatusData{Status: StatusFixed}),
			statusEv(t, 4, "bob", FindingStatusData{Status: StatusFixed, Amends: closeID}),
		}, foldWant{StatusFixed, nil, at(3)}},
		{"empty amendment after a real one", []Event{
			statusEv(t, 3, "ann", full),
			statusEv(t, 4, "bob", FindingStatusData{Status: StatusFixed, Reason: "and a test", Amends: closeID}),
			statusEv(t, 5, "cat", FindingStatusData{Status: StatusFixed, Amends: closeID}),
		}, foldWant{StatusFixed, &Resolution{
			Sha: "abc", Reason: "and a test", Actor: "ann", At: at(3),
			Amended: &Amended{Actor: "bob", At: at(4)},
		}, at(4)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := findingLog(t, tt.events...)
			checkFinding(t, log, tt.want)
			// Every applied event moves the task's updated, ignored ones too.
			task, _, _, _ := Fold(log)
			if !task.Updated.Equal(log[len(log)-1].Time) {
				t.Errorf("task updated %v, want %v", task.Updated, log[len(log)-1].Time)
			}
		})
	}
}

func TestResolutionNewCloseStartsNewSet(t *testing.T) {
	oldID := ev(t, 3, KindNote, nil).ID
	newID := ev(t, 4, KindNote, nil).ID
	tests := []struct {
		name          string
		first, second FindingStatusData
		resolution    *Resolution
	}{
		{
			"evidence close repeating status",
			FindingStatusData{Status: StatusFixed, Sha: "abc"},
			FindingStatusData{Status: StatusFixed, Sha: "def"},
			&Resolution{Sha: "def", Actor: "bob", At: at(4)},
		},
		{
			"close changing status",
			FindingStatusData{Status: StatusFixed},
			FindingStatusData{Status: StatusWontfix},
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := findingLog(t,
				statusEv(t, 3, "ann", tt.first),
				statusEv(t, 4, "bob", tt.second),
				// Names the replaced close, so it is ignored.
				statusEv(t, 5, "cat", FindingStatusData{Status: tt.second.Status, Reason: "late", Amends: oldID}),
			)
			checkFinding(t, log, foldWant{tt.second.Status, tt.resolution, at(4)})
			_, findings, _, _ := Fold(log)
			want := &Closing{IDs: []string{newID}, Actor: "bob", At: at(4)}
			if !reflect.DeepEqual(findings[0].Closing, want) {
				t.Errorf("closing = %+v, want %+v", findings[0].Closing, want)
			}
		})
	}
}

func TestResolutionMergedLogs(t *testing.T) {
	id := func(seq int) string { return ev(t, seq, KindNote, nil).ID }
	evid := func(status, sha, reason, amends string) FindingStatusData {
		return FindingStatusData{Status: status, Sha: sha, Reason: reason, Amends: amends}
	}
	bare := evid(StatusFixed, "", "", "")
	first := evid(StatusFixed, "abc", "why", "")

	// common is shared by both clones; a and b are one clone's events each,
	// from the same seq. want is given whether a's or b's ids sort first.
	type clone struct {
		actor string
		data  []FindingStatusData
	}
	tests := []struct {
		name           string
		common         []FindingStatusData
		a, b           clone
		aFirst, bFirst func(seq int) foldWant
	}{
		{
			name:   "amend and reopen",
			common: []FindingStatusData{first},
			a:      clone{"bob", []FindingStatusData{evid(StatusFixed, "", "more", id(3))}},
			b:      clone{"cat", []FindingStatusData{evid(StatusOpen, "", "", "")}},
			aFirst: func(n int) foldWant { return foldWant{StatusOpen, nil, at(n)} },
			bFirst: func(n int) foldWant { return foldWant{StatusOpen, nil, at(n)} },
		},
		{
			name:   "two amendments with different fields",
			common: []FindingStatusData{bare},
			a:      clone{"bob", []FindingStatusData{evid(StatusFixed, "def", "", id(3))}},
			b:      clone{"cat", []FindingStatusData{evid(StatusFixed, "", "more", id(3))}},
			aFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Sha: "def", Reason: "more", Actor: "ann", At: at(3),
					Amended: &Amended{"cat", at(n)}}, at(n)}
			},
			bFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Sha: "def", Reason: "more", Actor: "ann", At: at(3),
					Amended: &Amended{"bob", at(n)}}, at(n)}
			},
		},
		{
			name:   "two amendments of one field",
			common: []FindingStatusData{first},
			a:      clone{"bob", []FindingStatusData{evid(StatusFixed, "", "from a", id(3))}},
			b:      clone{"cat", []FindingStatusData{evid(StatusFixed, "", "from b", id(3))}},
			aFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Sha: "abc", Reason: "from b", Actor: "ann", At: at(3),
					Amended: &Amended{"cat", at(n)}}, at(n)}
			},
			bFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Sha: "abc", Reason: "from a", Actor: "ann", At: at(3),
					Amended: &Amended{"bob", at(n)}}, at(n)}
			},
		},
		{
			name: "two closes with evidence",
			a:    clone{"bob", []FindingStatusData{evid(StatusFixed, "aaa", "", "")}},
			b:    clone{"cat", []FindingStatusData{evid(StatusFixed, "", "from b", "")}},
			aFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Reason: "from b", Actor: "cat", At: at(n)}, at(n)}
			},
			bFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Sha: "aaa", Actor: "bob", At: at(n)}, at(n)}
			},
		},
		{
			// b amends its own bare close, which sorts second in one order.
			name: "two bare closes one amended",
			a:    clone{"bob", []FindingStatusData{bare}},
			b:    clone{"cat", []FindingStatusData{bare, evid(StatusFixed, "def", "", "B0")}},
			aFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Sha: "def", Actor: "bob", At: at(n - 1),
					Amended: &Amended{"cat", at(n)}}, at(n)}
			},
			bFirst: func(n int) foldWant {
				return foldWant{StatusFixed, &Resolution{Sha: "def", Actor: "cat", At: at(n - 1),
					Amended: &Amended{"cat", at(n)}}, at(n)}
			},
		},
		{
			name:   "amendment of a close before a reopen",
			common: []FindingStatusData{first, evid(StatusOpen, "", "", "")},
			a:      clone{"bob", []FindingStatusData{evid(StatusFixed, "", "late", id(3))}},
			b:      clone{"cat", []FindingStatusData{bare}},
			aFirst: func(int) foldWant { return foldWant{StatusFixed, nil, at(5)} },
			bFirst: func(int) foldWant { return foldWant{StatusFixed, nil, at(5)} },
		},
	}
	for _, tt := range tests {
		for _, order := range []struct {
			name       string
			aPre, bPre string
			want       func(seq int) foldWant
		}{
			{"a first", "01JE", "01JF", tt.aFirst},
			{"b first", "01JF", "01JE", tt.bFirst},
		} {
			t.Run(tt.name+"/"+order.name, func(t *testing.T) {
				var events []Event
				for i, d := range tt.common {
					events = append(events, statusEv(t, 3+i, "ann", d))
				}
				common := findingLog(t, events...)
				next := len(common) + 1
				last := next
				side := func(c clone, pre string) []Event {
					log := append([]Event(nil), common...)
					var ownClose string
					for i, d := range c.data {
						if d.Amends == "B0" {
							d.Amends = ownClose
						}
						e := statusEv(t, next+i, c.actor, d)
						e.ID = pre + e.ID[4:]
						if d.Amends == "" {
							ownClose = e.ID
						}
						last = max(last, e.Seq)
						log = append(log, e)
					}
					return log
				}
				a, b := side(tt.a, order.aPre), side(tt.b, order.bPre)
				checkFinding(t, Merge(a, b), order.want(last))
				checkFinding(t, Merge(b, a), order.want(last))
			})
		}
	}
}

func TestResolutionCloserAndAmender(t *testing.T) {
	closeID := ev(t, 3, KindNote, nil).ID
	log := findingLog(t,
		statusEv(t, 3, "ann", FindingStatusData{Status: StatusDeferred}),
		statusEv(t, 4, "bob", FindingStatusData{Status: StatusDeferred}),
		statusEv(t, 5, "cat", FindingStatusData{Status: StatusDeferred, Reason: "later", Amends: closeID}),
	)
	checkFinding(t, log, foldWant{StatusDeferred, &Resolution{
		Reason: "later", Actor: "ann", At: at(3), Amended: &Amended{"cat", at(5)},
	}, at(5)})
	_, findings, _, _ := Fold(log)
	want := &Closing{IDs: []string{closeID, log[3].ID}, Actor: "ann", At: at(3)}
	if !reflect.DeepEqual(findings[0].Closing, want) {
		t.Errorf("closing = %+v, want %+v", findings[0].Closing, want)
	}
}

func TestResolutionGoldenJSON(t *testing.T) {
	event := func(d FindingStatusData) Event {
		e := goldenEvents(t)[KindFindingStatus]
		n, err := NewEvent(KindFindingStatus, d)
		if err != nil {
			t.Fatal(err)
		}
		e.Data = n.Data
		return e
	}
	const sha = "0123456789abcdef0123456789abcdef01234567"
	closing := event(FindingStatusData{Finding: "F1", Status: StatusFixed, Sha: sha, Reason: "added the owner check"})
	amending := event(FindingStatusData{Finding: "F1", Status: StatusFixed, Reason: "and a test for it", Amends: closing.ID})
	amending.ID, amending.Seq = "01JD0000000000000000000003", 4
	amending.Actor, amending.Time = "bob", amending.Time.Add(time.Hour)
	t.Run("event with sha and reason", func(t *testing.T) { checkGolden(t, "event-finding-status-resolution", closing) })
	t.Run("event with amends", func(t *testing.T) { checkGolden(t, "event-finding-status-amends", amending) })

	base := goldenEvents(t)
	created, finding := base[KindCreated], base[KindFinding]
	created.Seq, finding.Seq = 1, 2
	finding.ID = "01JD0000000000000000000002"
	_, findings, _, skipped := Fold([]Event{created, finding, closing, amending})
	if skipped != 0 || len(findings) != 1 {
		t.Fatalf("skipped %d, %d findings", skipped, len(findings))
	}
	t.Run("finding", func(t *testing.T) { checkGolden(t, "finding-resolution", findings[0]) })
}
