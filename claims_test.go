package eventlog

import "testing"

func claimEv(t *testing.T, seq int, d ClaimData) Event { return ev(t, seq, KindClaim, d) }

func TestClaimTable(t *testing.T) {
	c := func(id, prev string) ClaimData {
		return ClaimData{Action: "claim", ID: id, Holder: "h" + id, Prev: prev}
	}
	to := func(id, prev string) ClaimData {
		return ClaimData{Action: "take-over", ID: id, Holder: "h" + id, Prev: prev}
	}
	rel := func(id string) ClaimData { return ClaimData{Action: "release", ID: id} }
	tests := []struct {
		name    string
		in      []ClaimData
		current string // "" means nil
		skipped int
	}{
		{"fresh claim", []ClaimData{c("A", "")}, "A", 0},
		{"claim with prev current", []ClaimData{c("A", ""), c("B", "A")}, "B", 0},
		{"claim over current wrong prev", []ClaimData{c("A", ""), c("B", "")}, "A", 1},
		{"claim with prev but none current", []ClaimData{c("A", "X")}, "", 1},
		{"take-over", []ClaimData{c("A", ""), to("B", "A")}, "B", 0},
		{"take-over none current", []ClaimData{to("B", "A")}, "", 1},
		{"take-over wrong prev", []ClaimData{c("A", ""), to("B", "X")}, "A", 1},
		{"release current", []ClaimData{c("A", ""), rel("A")}, "", 0},
		{"release non-current", []ClaimData{c("A", ""), rel("X")}, "A", 1},
		{"release none", []ClaimData{rel("A")}, "", 1},
		{"unknown action", []ClaimData{{Action: "steal", ID: "A"}}, "", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evs := []Event{createdEv(t)}
			for i, d := range tc.in {
				evs = append(evs, claimEv(t, i+2, d))
			}
			task, _, _, skipped := Fold(evs)
			got := ""
			if task.Claim != nil {
				got = task.Claim.ID
			}
			if got != tc.current || skipped != tc.skipped {
				t.Errorf("current=%q skipped=%d", got, skipped)
			}
		})
	}
}

func TestClaimFields(t *testing.T) {
	task, _, _, _ := Fold([]Event{createdEv(t), claimEv(t, 2, ClaimData{Action: "claim", ID: "A", Holder: "h", Sha: "abc"})})
	c := task.Claim
	if c == nil || c.Holder != "h" || c.Sha != "abc" || c.Actor != "andrew" || c.Since.IsZero() {
		t.Fatalf("%+v", c)
	}
}

func TestClaimIDReuse(t *testing.T) {
	c := func(id, prev string) ClaimData { return ClaimData{Action: "claim", ID: id, Holder: "h", Prev: prev} }
	to := func(id, prev string) ClaimData {
		return ClaimData{Action: "take-over", ID: id, Holder: "h", Prev: prev}
	}
	rel := func(id string) ClaimData { return ClaimData{Action: "release", ID: id} }
	tests := []struct {
		name    string
		in      []ClaimData
		current string
	}{
		{"take-over reusing current id", []ClaimData{c("A", ""), to("A", "A")}, "A"},
		{"claim reusing released id", []ClaimData{c("A", ""), rel("A"), c("A", "")}, ""},
		{"take-over reusing taken-over id", []ClaimData{c("A", ""), to("B", "A"), to("A", "B")}, "B"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evs := []Event{createdEv(t)}
			for i, d := range tc.in {
				evs = append(evs, claimEv(t, i+2, d))
			}
			task, _, _, skipped := Fold(evs)
			got := ""
			if task.Claim != nil {
				got = task.Claim.ID
			}
			want := 1
			if got != tc.current || skipped != want {
				t.Errorf("current=%q skipped=%d", got, skipped)
			}
		})
	}
}
