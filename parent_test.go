package eventlog

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

var parentLink = ExternalData{Kind: "github", Host: "github.com", Project: "o/r", Key: "A-7"}

// parentOf is what the tracker shows when parentLink's parent is the issue key.
func parentOf(key string) *TrackerParent {
	return &TrackerParent{Kind: "github", Host: "github.com", Project: "o/r", Child: "A-7", Issue: key}
}

func parentSync(rev string, p *TrackerParent) TrackerSyncData {
	return TrackerSyncData{At: t0, Rev: rev, Values: map[string]any{"title": rev}, Parent: p}
}

func linkedLog(t *testing.T) []Event {
	link := parentLink
	return []Event{ev(t, 1, KindCreated, CreatedData{Short: "t-0001", Slug: "s", State: "todo", External: &link})}
}

// foldParents folds log, which must skip nothing, and returns the link.
func foldParents(t *testing.T, log []Event) *External {
	t.Helper()
	task, _, _, skipped := Fold(log)
	if skipped != 0 {
		t.Fatalf("skipped = %d, want 0", skipped)
	}
	return task.External
}

func seen(x *External) []string {
	if x == nil {
		return nil
	}
	return x.SeenParents
}

func TestTrackerParentRoundTrips(t *testing.T) {
	const head = `{"at":"2026-11-22T10:00:00Z","rev":"r1"`
	const tracker = `,"parent":{"kind":"github","host":"github.com","project":"o/r","child":"A-7"`
	for name, c := range map[string]struct {
		parent *TrackerParent
		want   string
	}{
		"did not look": {nil, head + `}`},
		"parent":       {parentOf("3"), head + tracker + `,"issue":"3"}}`},
		"foreign": {
			&TrackerParent{Kind: "github", Host: "github.com", Project: "o/r", Child: "A-7", Foreign: "o/other#5"},
			head + tracker + `,"foreign":"o/other#5"}}`,
		},
		"none": {parentOf(""), head + tracker + `}}`},
	} {
		t.Run(name, func(t *testing.T) {
			d := TrackerSyncData{At: t0, Rev: "r1", Parent: c.parent}
			raw, err := json.Marshal(d)
			if err != nil || string(raw) != c.want {
				t.Fatalf("got %s, %v\nwant %s", raw, err, c.want)
			}
			var back TrackerSyncData
			if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(back, d) {
				t.Fatalf("back = %+v, %v", back, err)
			}
		})
	}
}

func TestTrackerParentFoldSync(t *testing.T) {
	with := func(change func(*TrackerParent)) *TrackerParent {
		p := parentOf("4")
		change(p)
		return p
	}
	for name, c := range map[string]struct {
		parent *TrackerParent
		adds   bool
	}{
		"parent":              {parentOf("4"), true},
		"host in any case":    {with(func(p *TrackerParent) { p.Host = "GitHub.com" }), true},
		"project in any case": {with(func(p *TrackerParent) { p.Project = "O/R" }), true},
		"child in any case":   {with(func(p *TrackerParent) { p.Child = "a-7" }), true},
		"left out":            {nil, false},
		"foreign":             {with(func(p *TrackerParent) { p.Issue, p.Foreign = "", "o/other#5" }), false},
		"child alone":         {parentOf(""), false},
		"no kind":             {with(func(p *TrackerParent) { p.Kind = "" }), false},
		"no child":            {with(func(p *TrackerParent) { p.Child = "" }), false},
		"issue and foreign":   {with(func(p *TrackerParent) { p.Foreign = "o/other#5" }), false},
		"other kind":          {with(func(p *TrackerParent) { p.Kind = "gitlab" }), false},
		"kind in other case":  {with(func(p *TrackerParent) { p.Kind = "GitHub" }), false},
		"other host":          {with(func(p *TrackerParent) { p.Host = "example.com" }), false},
		"other project":       {with(func(p *TrackerParent) { p.Project = "o/other" }), false},
		"other child":         {with(func(p *TrackerParent) { p.Child = "8" }), false},
	} {
		t.Run("sync/"+name, func(t *testing.T) {
			log := append(linkedLog(t),
				ev(t, 2, KindTrackerSync, parentSync("r1", parentOf("3"))),
				ev(t, 3, KindTrackerSync, parentSync("r2", c.parent)))
			want := []string{"3"}
			if c.adds {
				want = append(want, "4")
			}
			x := foldParents(t, log)
			if !slices.Equal(seen(x), want) || x.Rev != "r2" || x.Snapshot["title"] != "r2" {
				t.Fatalf("link = %+v, want parents %v and snapshot r2", x, want)
			}
		})
		t.Run("created/"+name, func(t *testing.T) {
			link, snap := parentLink, parentSync("r1", c.parent)
			x := foldParents(t, []Event{ev(t, 1, KindCreated, CreatedData{State: "todo", External: &link, Snapshot: &snap})})
			var want []string
			if c.adds {
				want = []string{"4"}
			}
			if !slices.Equal(seen(x), want) || x.Rev != "r1" || x.Snapshot["title"] != "r1" {
				t.Fatalf("link = %+v, want parents %v and snapshot r1", x, want)
			}
		})
	}
}

func TestTrackerParentFoldRelink(t *testing.T) {
	with := func(change func(*ExternalData)) ExternalData {
		d := parentLink
		change(&d)
		return d
	}
	for name, c := range map[string]struct {
		links []ExternalData
		keeps bool
	}{
		"same issue": {[]ExternalData{parentLink}, true},
		"same issue in other case": {[]ExternalData{with(func(d *ExternalData) {
			d.Host, d.Project, d.Key = "GitHub.com", "O/R", "a-7"
		})}, true},
		"other kind":    {[]ExternalData{with(func(d *ExternalData) { d.Kind = "gitlab" })}, false},
		"other host":    {[]ExternalData{with(func(d *ExternalData) { d.Host = "example.com" })}, false},
		"other project": {[]ExternalData{with(func(d *ExternalData) { d.Project = "o/other" })}, false},
		"other key":     {[]ExternalData{with(func(d *ExternalData) { d.Key = "8" })}, false},
		"cleared":       {[]ExternalData{{}}, false},
		"back again":    {[]ExternalData{with(func(d *ExternalData) { d.Key = "8" }), parentLink}, false},
	} {
		t.Run(name, func(t *testing.T) {
			log := append(linkedLog(t), ev(t, 2, KindTrackerSync, parentSync("r1", parentOf("3"))))
			for i, d := range c.links {
				log = append(log, ev(t, 3+i, KindExternal, d))
			}
			var want []string
			if c.keeps {
				want = []string{"3"}
			}
			if x := foldParents(t, log); !slices.Equal(seen(x), want) {
				t.Fatalf("parents = %v, want %v", seen(x), want)
			}
		})
	}
}

func TestTrackerParentStaysSeen(t *testing.T) {
	foreign := parentOf("")
	foreign.Foreign = "o/other#5"
	log := linkedLog(t)
	for i, p := range []*TrackerParent{parentOf("B-3"), parentOf("4"), foreign, parentOf(""), nil, parentOf("b-3")} {
		log = append(log, ev(t, i+2, KindTrackerSync, parentSync("r", p)))
	}
	x := foldParents(t, log)
	if want := []string{"B-3", "4"}; !slices.Equal(seen(x), want) {
		t.Fatalf("parents = %v, want %v", seen(x), want)
	}
	if x.ParentKey != "" {
		t.Fatalf("parentKey = %q, want it unchanged", x.ParentKey)
	}
}

func TestTrackerParentOfWrongTypeSkipsEvent(t *testing.T) {
	log := append(linkedLog(t), ev(t, 2, KindTrackerSync, json.RawMessage(`{"rev":"r1","parent":"3"}`)))
	task, _, _, skipped := Fold(log)
	if skipped != 1 || task.External.Rev != "" {
		t.Fatalf("skipped = %d, link = %+v", skipped, task.External)
	}
}

func TestValidTrackerParent(t *testing.T) {
	for _, d := range []TrackerParent{
		{Kind: "jira", Child: "1"},
		{Kind: "jira", Child: "1", Issue: "2"},
		{Kind: "jira", Child: "1", Foreign: "x"},
	} {
		if !ValidTrackerParent(d) {
			t.Errorf("ValidTrackerParent(%+v) = false", d)
		}
	}
	for _, d := range []TrackerParent{
		{Child: "1"}, {Kind: "jira"}, {Kind: "jira", Child: "1", Issue: "2", Foreign: "x"},
	} {
		if ValidTrackerParent(d) {
			t.Errorf("ValidTrackerParent(%+v) = true", d)
		}
	}
}

func TestSawTrackerParent(t *testing.T) {
	x := &External{SeenParents: []string{"B-3"}}
	for _, key := range []string{"B-3", "b-3"} {
		if !x.SawParent(key) {
			t.Errorf("SawParent(%q) = false", key)
		}
	}
	var none *External
	if x.SawParent("4") || x.SawParent("") || none.SawParent("B-3") {
		t.Error("SawParent = true for another key, an empty key or a nil link")
	}
	if (&External{SeenParents: []string{""}}).SawParent("") {
		t.Error("SawParent is true for an empty key")
	}
}

func TestTrackerParentSurvivesMerge(t *testing.T) {
	base := linkedLog(t)
	// Spacing and member order that a re-encoding would not keep.
	raw := json.RawMessage(`{"rev":"r1","parent":{"issue":"3","child":"A-7","project":"o/r","host":"github.com","kind":"github"}}`)
	sync := ev(t, 3, KindTrackerSync, nil)
	sync.Data = raw
	ours := append(slices.Clone(base), sync)

	merged := Merge(ours, base)
	if len(merged) != 2 || !bytes.Equal(merged[1].Data, raw) {
		t.Fatalf("merged = %+v", merged)
	}
	if x := foldParents(t, merged); !slices.Equal(seen(x), []string{"3"}) {
		t.Fatalf("parents = %v, want [3]", seen(x))
	}

	other := parentLink
	other.Key = "8"
	theirs := append(slices.Clone(base), ev(t, 2, KindExternal, other))
	if x := foldParents(t, Merge(ours, theirs)); x.Key != "8" || seen(x) != nil {
		t.Fatalf("link = %+v, want issue 8 with no parents", x)
	}
}

func TestGoldenJSONTrackerParent(t *testing.T) {
	base := goldenEvents(t)
	parent := func(key string) *TrackerParent {
		return &TrackerParent{Kind: "github", Host: "github.com", Project: "o/r", Child: "7", Issue: key}
	}
	var created CreatedData
	var snap TrackerSyncData
	if !decode(base[KindCreated], &created) || !decode(base[KindTrackerSync], &snap) {
		t.Fatal("golden payloads do not parse")
	}
	created.Snapshot.Parent = parent("3")
	snap.Parent = parent("4")
	with := func(e Event, data any) Event {
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		e.Data = raw
		return e
	}
	first, later := with(base[KindCreated], created), with(base[KindTrackerSync], snap)
	t.Run("event-created", func(t *testing.T) { checkGolden(t, "event-created-parent", first) })
	t.Run("event-tracker-sync", func(t *testing.T) { checkGolden(t, "event-tracker-sync-parent", later) })

	first.Seq = 1
	later.Seq, later.ID = 2, "01JD0000000000000000000002"
	task, _, _, skipped := Fold([]Event{first, later})
	if skipped != 0 {
		t.Fatalf("skipped = %d", skipped)
	}
	t.Run("task", func(t *testing.T) { checkGolden(t, "task-parent", task) })
}
