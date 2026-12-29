package eventlog

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// Version is the event format eventlog writes and reads. A reader skips an
// event whose V it does not know.
const Version = 1

// Event kinds. A reader skips a kind it does not know.
const (
	KindCreated       = "created"
	KindTransition    = "transition"
	KindField         = "field"
	KindCount         = "count"
	KindFinding       = "finding"
	KindFindingStatus = "finding-status"
	KindNote          = "note"
	KindParent        = "parent"
	KindExternal      = "external"
	KindTrackerSync   = "tracker-sync"
	KindTrackerReport = "tracker-report"
	KindTrackerPush   = "tracker-push"
	KindEval          = "eval"
	KindClaim         = "claim"
	KindUsage         = "usage"
)

// KnownKind reports whether eventlog understands kind.
func KnownKind(kind string) bool {
	switch kind {
	case KindCreated, KindTransition, KindField, KindCount,
		KindFinding, KindFindingStatus, KindNote,
		KindParent, KindExternal, KindTrackerSync, KindTrackerReport, KindTrackerPush,
		KindEval, KindClaim, KindUsage:
		return true
	}
	return false
}

// Event is one line of a task log. Events are ordered by (Seq, ID); Seq counts
// from 1 within a log and ID is a ULID, unique across writers.
type Event struct {
	V     int             `json:"v"`
	ID    string          `json:"id"`
	Seq   int             `json:"seq"`
	Time  time.Time       `json:"time"`
	Actor string          `json:"actor"`
	Kind  string          `json:"kind"`
	Data  json.RawMessage `json:"data"`
	// Cause says which event a hook was running for when it wrote this one.
	// Fold ignores it.
	Cause *Cause `json:"cause,omitempty"`
	// Once is the --once key of the write that made this event. A write whose
	// key is already in the log is a repeat. Fold ignores it.
	Once string `json:"once,omitempty"`
}

// Cause records what made a write: the event a hook ran for, the hook, and
// how many hook writes deep the chain is.
type Cause struct {
	Event string `json:"event"`
	Hook  string `json:"hook"`
	Depth int    `json:"depth"`
}

// NewEvent returns an event of kind with data marshalled as its payload, for
// an Update callback to return. The store fills V, ID, Seq, Time and Actor.
func NewEvent(kind string, data any) (Event, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return Event{}, fmt.Errorf("new %s event: %w", kind, err)
	}
	return Event{Kind: kind, Data: raw}, nil
}

// CreatedData is the payload of the first event in a task log. The task's id
// is the event's id.
type CreatedData struct {
	Short    string         `json:"short"`
	Slug     string         `json:"slug"`
	Title    string         `json:"title,omitempty"`
	Body     string         `json:"body,omitempty"`
	Branch   string         `json:"branch,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
	Workflow WorkflowRef    `json:"workflow"`
	State    string         `json:"state"`
	// Parent, External and Snapshot are folded as the parent, external and
	// tracker-sync events would be.
	Parent   string           `json:"parent,omitempty"`
	External *ExternalData    `json:"external,omitempty"`
	Snapshot *TrackerSyncData `json:"snapshot,omitempty"`
}

// ParentData sets a task's parent: a task id, or "" to clear it.
type ParentData struct {
	Task string `json:"task"`
}

// ExternalData links a task to an issue in a tracker. Owned lists the rig
// fields the tracker owns; Type is the tracker's own level label; ParentKey is
// the issue's parent when that parent has no task yet, or, when the parent has
// a task, the parent key push confirmed attached. An external event whose
// Kind and Key are both empty clears the task's link and drops its snapshot;
// Stamp refuses it on a task that is not linked, and refuses an event with only
// one of Kind and Key.
type ExternalData struct {
	Kind      string   `json:"kind"`
	Host      string   `json:"host,omitempty"`
	Project   string   `json:"project,omitempty"`
	Key       string   `json:"key"`
	URL       string   `json:"url,omitempty"`
	Type      string   `json:"type,omitempty"`
	Owned     []string `json:"owned,omitempty"`
	ParentKey string   `json:"parentKey,omitempty"`
}

// TrackerSyncData is a snapshot of the owned fields as the tracker last gave
// them, and the tracker's revision. Parent is the issue's parent as the tracker
// showed it. Left out, the writer did not look or could not tell; it does not
// mean the issue has no parent, and it clears nothing. See TrackerParent.
type TrackerSyncData struct {
	At     time.Time      `json:"at"`
	Rev    string         `json:"rev,omitempty"`
	Values map[string]any `json:"values,omitempty"`
	Parent *TrackerParent `json:"parent,omitempty"`
}

// TrackerParent names the parent the tracker showed for the issue Child, in the
// tracker of Kind, Host and Project. Issue is the parent's key there; Foreign is
// a parent with no key there, such as one in another project. With Child alone,
// the tracker reports parents and answered none.
//
// Fold adds Issue to External.SeenParents only when Kind, Host, Project and
// Child are those of the task's link. A left-out parent, one without Issue, or
// one ValidTrackerParent refuses changes nothing there: only an external event
// for another issue, or one that clears the link, empties it.
type TrackerParent struct {
	Kind    string `json:"kind"`
	Host    string `json:"host,omitempty"`
	Project string `json:"project,omitempty"` // set for GitHub and GitLab, as on the link
	Child   string `json:"child"`             // key of the issue that was read
	Issue   string `json:"issue,omitempty"`   // key of its parent
	Foreign string `json:"foreign,omitempty"` // such as "o/other#5" or a URL
}

// TrackerReportData records what `rig tracker report` sent to the issue Key of
// a tracker of Kind. Status and Comment are set only for a part that was sent;
// the comment is recorded by a digest of its body, never the body itself.
type TrackerReportData struct {
	Kind    string         `json:"kind"`
	Key     string         `json:"key"`
	Status  *ReportStatus  `json:"status,omitempty"`
	Comment *ReportComment `json:"comment,omitempty"`
	At      time.Time      `json:"at"`
}

// ReportStatus is a status change a report sent.
type ReportStatus struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Asked is the status name the report requested; To is the one the
	// tracker reached, which may be spelled differently (GitLab "open" ->
	// "opened").
	Asked string `json:"asked,omitempty"`
}

// ReportComment is a comment a report sent: its template kind (pr, state or
// summary), the id the tracker gave it, and the hex SHA-256 of its body.
type ReportComment struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

// TrackerPushData is a record `rig tracker push` writes in one of two shapes.
// Without Key it is the intent written before an issue is created: the marker
// label the issue will carry, and the tracker it goes to. A task with an
// intent and no link may already have an issue on the tracker; a retry finds
// it by the marker. With Key it is written in the same update as the link
// event it follows, and names the issue push linked: it marks that link as
// push's own. Parent, meaningful only with Key, is the parent issue key push
// confirmed attached; fold sets the link's ParentKey from it when the link is
// the same kind, host and key. Attach, also only with Key, is the parent key a
// create tried and failed to attach the issue to; it changes nothing on fold,
// and a later record with Parent closes it. Push owns a link only when such a
// record has the Seq after the link event and the same Time (one update).
type TrackerPushData struct {
	Marker  string `json:"marker"`
	Kind    string `json:"kind"`
	Host    string `json:"host,omitempty"`
	Project string `json:"project,omitempty"`
	Key     string `json:"key,omitempty"`
	Parent  string `json:"parent,omitempty"`
	Attach  string `json:"attach,omitempty"`
}

// TransitionData moves a task from one state to another. Sha, PR and Reason
// are recorded when the move carries them.
type TransitionData struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Sha    string `json:"sha,omitempty"`
	PR     int    `json:"pr,omitempty"`
	Reason string `json:"reason,omitempty"`
	Claim  string `json:"claim,omitempty"`
}

// FieldData sets one field. The names "title" and "body" set the task's
// Title and Body; every other name goes into Fields.
type FieldData struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// CountData adds By to a counter.
type CountData struct {
	Counter string `json:"counter"`
	By      int    `json:"by"`
	Reason  string `json:"reason,omitempty"`
	Claim   string `json:"claim,omitempty"`
}

// FindingData records a new finding. The store fills ID, Short and Key when
// they are empty.
type FindingData struct {
	ID       string         `json:"id"`
	Short    string         `json:"short"`
	Severity string         `json:"severity"`
	Key      string         `json:"key"`
	Summary  string         `json:"summary"`
	Path     string         `json:"path,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
	Sha      string         `json:"sha,omitempty"`
}

// FindingStatusData sets a finding's status. Finding is the finding's id; the
// store accepts its short id and writes the full one. Sha is the commit the
// closer claims fixes it, not proof that it does; Reason says why it was
// closed. Both fold into Finding.Resolution and are ignored on "open".
//
// Amends is the id of a close being added to. Such an event closes and reopens
// nothing: the values it gives replace the stored ones and the others stay. It
// is ignored, without counting as skipped, unless it gives a Sha or a Reason,
// Amends is one of Finding.Closing.IDs and Status is the finding's status. An
// accepted one also moves the finding's Updated. A reader older than v0.5.0
// ignores Amends and applies Status, so it can show a reopened finding as closed.
type FindingStatusData struct {
	Finding string `json:"finding"`
	Status  string `json:"status"`
	Sha     string `json:"sha,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Amends  string `json:"amends,omitempty"`
}

// NoteData records a note. The store fills ID and Short when they are empty.
type NoteData struct {
	ID    string `json:"id"`
	Short string `json:"short"`
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Sha   string `json:"sha,omitempty"`
}

// Flake records a test that failed and was dispositioned in an eval.
type Flake struct {
	Test        string `json:"test"`
	Disposition string `json:"disposition"`
}

// Skip records skipped tests and why.
type Skip struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

// EvalData records an evaluation result bound to a commit. Id, Stage, Verdict
// and Sha are required. The writer fills Short.
type EvalData struct {
	ID       string            `json:"id"`
	Short    string            `json:"short,omitempty"`
	Stage    string            `json:"stage"`
	Verdict  string            `json:"verdict"`
	Sha      string            `json:"sha"`
	Repo     string            `json:"repo,omitempty"`
	Base     string            `json:"base,omitempty"`
	Mode     string            `json:"mode,omitempty"`
	Range    string            `json:"range,omitempty"`
	Spec     string            `json:"spec,omitempty"`
	Run      string            `json:"run,omitempty"`
	Criteria map[string]string `json:"criteria,omitempty"`
	Flakes   []Flake           `json:"flakes,omitempty"`
	Skips    []Skip            `json:"skips,omitempty"`
	Evidence []string          `json:"evidence,omitempty"`
	Claim    string            `json:"claim,omitempty"`
}

// Claim actions.
const (
	ClaimActionClaim    = "claim"
	ClaimActionTakeOver = "take-over"
	ClaimActionRelease  = "release"
)

// ClaimData claims, takes over or releases a task. Holder is an opaque token.
// Prev is the id of the claim being replaced.
type ClaimData struct {
	Action string `json:"action"`
	ID     string `json:"id"`
	Holder string `json:"holder,omitempty"`
	Prev   string `json:"prev,omitempty"`
	Sha    string `json:"sha,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// UsageData is the token usage of one model in one session or subagent. Source,
// Model and Session are required. Tokens is the total so far on the task: a
// later event with the same Key replaces the record whole. Compare two with
// reflect.DeepEqual; == does not compile.
type UsageData struct {
	Source    string      `json:"source"`
	Model     string      `json:"model"`
	Session   string      `json:"session"`
	Agent     string      `json:"agent,omitempty"`
	AgentType string      `json:"agentType,omitempty"`
	Tokens    UsageTokens `json:"tokens"`
}

// UsageTokens counts tokens; nil means "not reported". Input and Output are
// required. The counts do not overlap, except Reasoning, which is part of
// Output. Input excludes cached tokens: a writer whose harness counts them in
// its input (Codex) must subtract them. CacheWrite is only for writes whose
// lifetime the harness does not give. Compare two with reflect.DeepEqual; ==
// does not compile.
type UsageTokens struct {
	_            [0]func() // makes == a compile error: it would compare addresses
	Input        *int64    `json:"input"`
	CacheRead    *int64    `json:"cacheRead,omitempty"`
	CacheWrite   *int64    `json:"cacheWrite,omitempty"`
	CacheWrite5m *int64    `json:"cacheWrite5m,omitempty"`
	CacheWrite1h *int64    `json:"cacheWrite1h,omitempty"`
	Output       *int64    `json:"output"`
	Reasoning    *int64    `json:"reasoning,omitempty"`
}

// Total is the sum of every count but Reasoning. nil counts as 0, and the sum
// stops at the largest int64.
func (t UsageTokens) Total() int64 {
	var sum int64
	for _, c := range []*int64{t.Input, t.CacheRead, t.CacheWrite, t.CacheWrite5m, t.CacheWrite1h, t.Output} {
		switch {
		case c == nil:
		case *c > 0 && sum > math.MaxInt64-*c:
			return math.MaxInt64
		default:
			sum += *c
		}
	}
	return sum
}

// UsageKey is what makes two usage events the same record.
type UsageKey struct{ Source, Session, Agent, Model string }

// Key returns d's UsageKey.
func (d UsageData) Key() UsageKey {
	return UsageKey{Source: d.Source, Session: d.Session, Agent: d.Agent, Model: d.Model}
}
