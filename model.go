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
