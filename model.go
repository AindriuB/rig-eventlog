package eventlog

import (
	"slices"
	"strings"
	"time"
)

// Finding statuses.
const (
	StatusOpen     = "open"
	StatusFixed    = "fixed"
	StatusWontfix  = "wontfix"
	StatusDeferred = "deferred"
)

// ValidStatus reports whether s is a finding status.
func ValidStatus(s string) bool {
	switch s {
	case StatusOpen, StatusFixed, StatusWontfix, StatusDeferred:
		return true
	}
	return false
}

// WorkflowRef names the workflow, and its version, a task was created under.
type WorkflowRef struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
}

// Task is the state a task log folds to.
type Task struct {
	ID       string         `json:"id"`
	Short    string         `json:"short"`
	Slug     string         `json:"slug"`
	Title    string         `json:"title"`
	Body     string         `json:"body"`
	Fields   map[string]any `json:"fields"`
	Workflow WorkflowRef    `json:"workflow"`
	// State is the state the log alone gives (the recorded state).
	State string `json:"state"`
	// Previous is the from-state of the latest transition.
	Previous string `json:"previous,omitempty"`
	// StateSha is the sha recorded by the transition into the current state,
	// or "" when that transition recorded none.
	StateSha string            `json:"stateSha,omitempty"`
	Shas     map[string]string `json:"shas"`
	Branch   string            `json:"branch"`
	// Parent is the id of the task's parent, or "".
	Parent string `json:"parent,omitempty"`
	// External is the issue the task is linked to, or nil.
	External     *External      `json:"external,omitempty"`
	PR           int            `json:"pr,omitempty"`
	Reason       string         `json:"reason,omitempty"`
	Counters     map[string]int `json:"counters"`
	OpenFindings int            `json:"openFindings"`
	// Skipped counts log lines and events rig could not read; the task's
	// state is then only what the readable part says.
	Skipped int `json:"skipped,omitempty"`
	// Evals holds every eval in log order, superseded ones included.
	Evals []Eval `json:"evals,omitempty"`
	// Usage holds the latest usage record per UsageKey, in the order each key
	// was first seen.
	Usage []UsageData `json:"usage,omitempty"`
	// Claim is the current claim, or nil.
	Claim   *Claim    `json:"claim,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// External is a task's link to a tracker issue. SyncedAt, Rev and Snapshot
// come from the latest tracker snapshot.
//
// SeenParents has the key of every parent the tracker showed under the current
// link, in the order first seen, once each in any case. Its keys belong to the
// link's Kind, Host and Project, so compare them only with an issue there. A
// sync with a left-out parent, or showing none, keeps them. An external event
// for another kind, host, project or key, or one that clears the link, empties
// them.
type External struct {
	Kind      string         `json:"kind"`
	Host      string         `json:"host,omitempty"`
	Project   string         `json:"project,omitempty"`
	Key       string         `json:"key"`
	URL       string         `json:"url,omitempty"`
	Type      string         `json:"type,omitempty"`
	Owned     []string       `json:"owned,omitempty"`
	ParentKey string         `json:"parentKey,omitempty"`
	SyncedAt  time.Time      `json:"syncedAt,omitzero"`
	Rev       string         `json:"rev,omitempty"`
	Snapshot  map[string]any `json:"snapshot,omitempty"`

	SeenParents []string `json:"seenParents,omitempty"`
}

// SawParent reports whether SeenParents has key, in any case. It is false for
// a nil link and for an empty key.
func (x *External) SawParent(key string) bool {
	return x != nil && key != "" &&
		slices.ContainsFunc(x.SeenParents, func(k string) bool { return strings.EqualFold(k, key) })
}

// Finding is one review finding on a task.
type Finding struct {
	ID       string         `json:"id"`
	Short    string         `json:"short"`
	Task     string         `json:"task"`
	Severity string         `json:"severity"`
	Status   string         `json:"status"`
	Key      string         `json:"key"`
	Summary  string         `json:"summary"`
	Path     string         `json:"path,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
	// Counters are the task's counters when the finding was added.
	Counters map[string]int `json:"counters"`
	Sha      string         `json:"sha,omitempty"`
	Created  time.Time      `json:"created"`
	Updated  time.Time      `json:"updated"`
	// Resolution says how the finding was closed, or nil.
	Resolution *Resolution `json:"resolution,omitempty"`
	// Closing is nil on an open finding.
	Closing *Closing `json:"-"`
}

// Resolution is what the log says about how a finding was closed. Sha is the
// commit the closer claims fixes it, not proof that it does. A later close with
// a Sha or a Reason replaces the whole record, and a reopen or a bare close
// with another status removes it. A bare close alone records none.
//
// An amendment replaces the Sha and Reason it gives, keeps Actor and At as the
// closer's, sets Amended and moves the finding's Updated. One with neither, or
// that names no close of the current one, or another status, is ignored. A
// reader older than v0.5.0 ignores amends and applies the status, so it can show
// a reopened finding as closed.
type Resolution struct {
	Sha     string    `json:"sha,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	Actor   string    `json:"actor"`             // who closed the finding
	At      time.Time `json:"at"`                // when
	Amended *Amended  `json:"amended,omitempty"` // who last added to it, and when
}

// Amended is who last added to a Resolution, and when.
type Amended struct {
	Actor string    `json:"actor"`
	At    time.Time `json:"at"`
}

// Closing names the closes that count as a finding's current one, for a writer
// of an amendment; IDs[0] is the one to amend. It is in no JSON. Actor and At
// are the first one's: the closer's. A bare close that repeats the status joins
// them; one with a sha or a reason, or another status, starts again. An
// amendment changes only the Resolution, such as its Sha, the closer's claimed
// commit, and the finding's Updated. It is ignored when it has no sha or reason,
// or names none of IDs or another status. A reader older than v0.5.0 ignores
// amends and applies the status, so it can show a reopened finding as closed.
type Closing struct {
	IDs   []string
	Actor string
	At    time.Time
}

// Note is an append-only record: a decision, what landed. Task is empty for
// a note that belongs to the repository.
type Note struct {
	ID      string    `json:"id"`
	Short   string    `json:"short"`
	Task    string    `json:"task,omitempty"`
	Kind    string    `json:"kind"`
	Text    string    `json:"text"`
	Sha     string    `json:"sha,omitempty"`
	Created time.Time `json:"created"`
}

// Eval is an evaluation result: EvalData plus the task, the writer and the
// event time.
type Eval struct {
	EvalData
	Task    string    `json:"task"`
	Actor   string    `json:"actor"`
	Created time.Time `json:"created"`
}

// Claim is a task's current claim.
type Claim struct {
	ID     string    `json:"id"`
	Holder string    `json:"holder"`
	Sha    string    `json:"sha,omitempty"`
	Since  time.Time `json:"since"`
	Actor  string    `json:"actor"`
}
