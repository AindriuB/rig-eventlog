package eventlog

import (
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strings"
)

// SortEvents orders events by (Seq, ID), in place.
func SortEvents(events []Event) {
	sort.SliceStable(events, func(i, j int) bool { return eventLess(events[i], events[j]) })
}

func eventLess(a, b Event) bool {
	if a.Seq != b.Seq {
		return a.Seq < b.Seq
	}
	return a.ID < b.ID
}

// Fold turns a log into the task, findings and notes it records. Events are
// applied in (Seq, ID) order whatever order they are given in. An event whose
// V or Kind eventlog does not know, or whose payload does not parse, is
// skipped and counted. A log with no created event (the repository's notes
// log) folds to a zero Task.
func Fold(events []Event) (Task, []Finding, []Note, int) {
	sorted := append([]Event(nil), events...)
	SortEvents(sorted)

	var (
		task     Task
		findings []Finding
		notes    []Note
		skipped  int
		claimed  = map[string]bool{} // every claim id the task has used
	)
	for _, e := range sorted {
		if e.V != Version || !KnownKind(e.Kind) || !apply(&task, &findings, &notes, claimed, e) {
			skipped++
			continue
		}
		if e.Time.After(task.Updated) {
			task.Updated = e.Time
		}
	}
	task.OpenFindings = 0
	for _, f := range findings {
		if f.Status == StatusOpen {
			task.OpenFindings++
		}
	}
	if task.ID == "" {
		// A notes-only log describes no task.
		task = Task{}
	} else {
		task.Skipped = skipped
	}
	return task, findings, notes, skipped
}

// apply folds one event into the task, findings and notes. It returns false
// when the payload does not parse or names something that does not exist.
func apply(task *Task, findings *[]Finding, notes *[]Note, claimed map[string]bool, e Event) bool {
	switch e.Kind {
	case KindCreated:
		var d CreatedData
		if !decode(e, &d) || task.ID != "" {
			return false
		}
		*task = Task{
			ID: e.ID, Short: d.Short, Slug: d.Slug, Title: d.Title, Body: d.Body,
			Fields: map[string]any{}, Workflow: d.Workflow, State: d.State,
			Shas: map[string]string{}, Branch: d.Branch, Counters: map[string]int{},
			Created: e.Time, Updated: e.Time,
		}
		maps.Copy(task.Fields, d.Fields)
		task.Parent = d.Parent
		if d.External != nil {
			applyExternal(task, *d.External)
			if d.Snapshot != nil {
				applySync(task, *d.Snapshot)
			}
		}
	case KindParent:
		var d ParentData
		if !decode(e, &d) || task.ID == "" {
			return false
		}
		task.Parent = d.Task
	case KindExternal:
		var d ExternalData
		if !decode(e, &d) || task.ID == "" || (d.Kind == "") != (d.Key == "") {
			return false
		}
		if d.Kind == "" {
			if task.External == nil {
				return false
			}
			task.External = nil
			return true
		}
		applyExternal(task, d)
	case KindTrackerSync:
		var d TrackerSyncData
		if !decode(e, &d) || task.ID == "" || task.External == nil {
			return false
		}
		applySync(task, d)
	case KindTrackerReport:
		// A report changes nothing a task shows; `rig tracker report` reads
		// the log for it. It is applied only to count it as understood.
		var d TrackerReportData
		if !decode(e, &d) || task.ID == "" || !ValidReport(d) {
			return false
		}
	case KindTrackerPush:
		// An intent (no Key) changes nothing a task shows. A keyed record
		// with Parent sets the link's ParentKey when the link is the same
		// kind, host and key (in any case); otherwise it changes nothing.
		var d TrackerPushData
		if !decode(e, &d) || task.ID == "" || !ValidPush(d) {
			return false
		}
		if x := task.External; x != nil && d.Key != "" && d.Parent != "" &&
			x.Kind == d.Kind && strings.EqualFold(x.Host, d.Host) && strings.EqualFold(x.Key, d.Key) {
			x.ParentKey = d.Parent
		}
	case KindTransition:
		var d TransitionData
		if !decode(e, &d) || task.ID == "" || d.To == "" {
			return false
		}
		task.Previous, task.State = d.From, d.To
		task.StateSha, task.Reason = d.Sha, d.Reason
		if d.Sha != "" {
			task.Shas[d.To] = d.Sha
		}
		if d.PR != 0 {
			task.PR = d.PR
		}
	case KindField:
		var d FieldData
		if !decode(e, &d) || task.ID == "" || d.Name == "" {
			return false
		}
		switch d.Name {
		case "title", "body":
			s, ok := d.Value.(string)
			if !ok {
				return false
			}
			if d.Name == "title" {
				task.Title = s
			} else {
				task.Body = s
			}
		default:
			task.Fields[d.Name] = d.Value
		}
	case KindCount:
		var d CountData
		if !decode(e, &d) || task.ID == "" || d.Counter == "" {
			return false
		}
		task.Counters[d.Counter] += d.By
	case KindFinding:
		var d FindingData
		if !decode(e, &d) || task.ID == "" || d.ID == "" {
			return false
		}
		for _, f := range *findings {
			if f.ID == d.ID {
				return false
			}
		}
		*findings = append(*findings, Finding{
			ID: d.ID, Short: d.Short, Task: task.ID, Severity: d.Severity,
			Status: StatusOpen, Key: d.Key, Summary: d.Summary, Path: d.Path,
			Fields: d.Fields, Counters: maps.Clone(task.Counters), Sha: d.Sha,
			Created: e.Time, Updated: e.Time,
		})
	case KindFindingStatus:
		var d FindingStatusData
		if !decode(e, &d) || !ValidStatus(d.Status) {
			return false
		}
		i := FindFinding(*findings, d.Finding)
		if i < 0 {
			return false
		}
		f := &(*findings)[i]
		if d.Amends != "" {
			amendResolution(f, d, e)
			return true
		}
		closeFinding(f, d, e)
		f.Status, f.Updated = d.Status, e.Time
	case KindNote:
		var d NoteData
		if !decode(e, &d) || d.ID == "" {
			return false
		}
		*notes = append(*notes, Note{
			ID: d.ID, Short: d.Short, Task: task.ID, Kind: d.Kind, Text: d.Text, Sha: d.Sha,
			Created: e.Time,
		})
	case KindEval:
		var d EvalData
		if !decode(e, &d) || task.ID == "" || d.ID == "" || d.Stage == "" || d.Verdict == "" || d.Sha == "" {
			return false
		}
		for _, x := range task.Evals {
			if x.ID == d.ID {
				return false
			}
		}
		task.Evals = append(task.Evals, Eval{EvalData: d, Task: task.ID, Actor: e.Actor, Created: e.Time})
	case KindClaim:
		var d ClaimData
		if !decode(e, &d) || task.ID == "" || d.ID == "" {
			return false
		}
		cur := task.Claim
		// A fenced-out worker must not pass fencing again with a reused id.
		if d.Action != ClaimActionRelease && claimed[d.ID] {
			return false
		}
		switch d.Action {
		case ClaimActionClaim:
			if !((cur == nil && d.Prev == "") || (cur != nil && d.Prev == cur.ID)) {
				return false
			}
		case ClaimActionTakeOver:
			if cur == nil || d.Prev != cur.ID {
				return false
			}
		case ClaimActionRelease:
			if cur == nil || d.ID != cur.ID {
				return false
			}
			task.Claim = nil
			return true
		default:
			return false
		}
		claimed[d.ID] = true
		task.Claim = &Claim{ID: d.ID, Holder: d.Holder, Sha: d.Sha, Since: e.Time, Actor: e.Actor}
	case KindUsage:
		var d UsageData
		if !decode(e, &d) || task.ID == "" || !ValidUsage(d) {
			return false
		}
		key := d.Key()
		if i := slices.IndexFunc(task.Usage, func(u UsageData) bool { return u.Key() == key }); i >= 0 {
			task.Usage[i] = d
		} else {
			task.Usage = append(task.Usage, d)
		}
	default:
		return false
	}
	return true
}

// closeFinding records a status event without amends on f, which still has
// its old status.
func closeFinding(f *Finding, d FindingStatusData, e Event) {
	evidence := d.Sha != "" || d.Reason != ""
	switch {
	case d.Status == StatusOpen:
		f.Closing, f.Resolution = nil, nil
	case !evidence && d.Status == f.Status && f.Closing != nil:
		c := *f.Closing
		c.IDs = append(slices.Clip(c.IDs), e.ID)
		f.Closing = &c
	default:
		f.Closing = &Closing{IDs: []string{e.ID}, Actor: e.Actor, At: e.Time}
		f.Resolution = nil
		if evidence {
			f.Resolution = &Resolution{Sha: d.Sha, Reason: d.Reason, Actor: e.Actor, At: e.Time}
		}
	}
}

// amendResolution adds d to f's resolution when d gives a sha or a reason and
// names one of the current closes and f's status, and otherwise does nothing.
func amendResolution(f *Finding, d FindingStatusData, e Event) {
	c := f.Closing
	if d.Sha == "" && d.Reason == "" {
		return
	}
	if c == nil || d.Status != f.Status || !slices.Contains(c.IDs, d.Amends) {
		return
	}
	r := Resolution{Actor: c.Actor, At: c.At}
	if f.Resolution != nil {
		r = *f.Resolution
	}
	if d.Sha != "" {
		r.Sha = d.Sha
	}
	if d.Reason != "" {
		r.Reason = d.Reason
	}
	r.Amended = &Amended{Actor: e.Actor, At: e.Time}
	f.Resolution, f.Updated = &r, e.Time
}

// ValidReport reports whether d names an issue and at least one thing sent.
func ValidReport(d TrackerReportData) bool {
	return d.Kind != "" && d.Key != "" && (d.Status != nil || d.Comment != nil)
}

// ValidPush reports whether d names a marker and a tracker kind.
func ValidPush(d TrackerPushData) bool {
	return d.Marker != "" && d.Kind != ""
}

// ValidTrackerParent reports whether d names a tracker kind and the issue that
// was read, and not both a parent there and a foreign one.
func ValidTrackerParent(d TrackerParent) bool {
	return d.Kind != "" && d.Child != "" && (d.Issue == "" || d.Foreign == "")
}

// ValidUsage reports whether d names a source, model and session, gives input
// and output, has no negative count, and has no more reasoning than output.
func ValidUsage(d UsageData) bool {
	t := d.Tokens
	if d.Source == "" || d.Model == "" || d.Session == "" || t.Input == nil || t.Output == nil {
		return false
	}
	for _, c := range []*int64{t.Input, t.CacheRead, t.CacheWrite, t.CacheWrite5m, t.CacheWrite1h, t.Output, t.Reasoning} {
		if c != nil && *c < 0 {
			return false
		}
	}
	return t.Reasoning == nil || *t.Reasoning <= *t.Output
}

// applyExternal links task to d. A link written again keeps the snapshot
// already folded only when it is the same issue: the same kind, and the same
// host and key in any case. Otherwise the snapshot starts empty. SeenParents
// is kept only when the project matches too, in any case.
func applyExternal(task *Task, d ExternalData) {
	ext := &External{
		Kind: d.Kind, Host: d.Host, Project: d.Project, Key: d.Key, URL: d.URL,
		Type: d.Type, Owned: slices.Clone(d.Owned), ParentKey: d.ParentKey,
	}
	if old := task.External; old != nil && old.Kind == d.Kind &&
		strings.EqualFold(old.Host, d.Host) && strings.EqualFold(old.Key, d.Key) {
		ext.SyncedAt, ext.Rev, ext.Snapshot = old.SyncedAt, old.Rev, old.Snapshot
		if strings.EqualFold(old.Project, d.Project) {
			ext.SeenParents = old.SeenParents
		}
	}
	task.External = ext
}

// applySync records a tracker snapshot, and any parent it shows, on task's link.
func applySync(task *Task, d TrackerSyncData) {
	task.External.SyncedAt, task.External.Rev = d.At, d.Rev
	task.External.Snapshot = maps.Clone(d.Values)
	if p := d.Parent; p != nil {
		seeParent(task.External, *p)
	}
}

// seeParent adds p's issue to x.SeenParents when p is about x's issue.
func seeParent(x *External, p TrackerParent) {
	if p.Issue == "" || !ValidTrackerParent(p) || x.SawParent(p.Issue) {
		return
	}
	if p.Kind == x.Kind && strings.EqualFold(p.Host, x.Host) &&
		strings.EqualFold(p.Project, x.Project) && strings.EqualFold(p.Child, x.Key) {
		x.SeenParents = append(x.SeenParents, p.Issue)
	}
}

func decode(e Event, v any) bool {
	return json.Unmarshal(e.Data, v) == nil
}

// FindFinding returns the index of the finding whose id or short id is ref,
// or -1.
func FindFinding(findings []Finding, ref string) int {
	for i, f := range findings {
		if f.ID == ref || f.Short == ref {
			return i
		}
	}
	return -1
}
